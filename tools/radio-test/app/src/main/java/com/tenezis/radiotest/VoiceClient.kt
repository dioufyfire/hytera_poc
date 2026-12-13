package com.tenezis.radiotest

import android.content.Context
import android.media.MediaRecorder
import android.net.wifi.WifiManager
import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetSocketAddress
import java.nio.ByteBuffer
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread

/** Types de paquets : mêmes valeurs que tools/voice-proto/wire/wire.go. */
private object Wire {
    const val JOIN: Byte = 1
    const val REQUEST: Byte = 2
    const val GRANTED: Byte = 3
    const val DENIED: Byte = 4
    const val RELEASE: Byte = 5
    const val VOICE: Byte = 6
    const val IDLE: Byte = 7
    const val HEADER = 10
}

private const val SERVER_PORT = 50001
private const val BITRATE = 16000
private const val PLAY_RATE = 48000 // débit natif de la radio : évite une conversion
const val PACKET_MS = 60

// Chaque trame attend un peu avant l'envoi. Le bruit du bouton commence environ 60 ms avant
// que l'app apprenne le relâchement : ce délai permet de jeter la trame qui le contient.
private const val HOLD_MS = 40L
private const val PACKET_SAMPLES = RATE * PACKET_MS / 1000
private const val CATCH_UP_WINDOW = 8 // trames (environ 0,5 s)
private const val JITTER_MS = 60L // réserve avant lecture, absorbe les irrégularités du réseau

/**
 * Client voix du prototype : parle dans [talkGroup], joue ce qui arrive dans [listenGroup].
 * Pas d'authentification ni de chiffrement : réseau local uniquement.
 */
class VoiceClient(
    context: Context,
    private val host: String,
    private val talkGroup: Byte,
    private val listenGroup: Byte,
    private val log: (String) -> Unit,
) : AutoCloseable {
    constructor(context: Context, host: String, talkGroup: Int, listenGroup: Int, log: (String) -> Unit) :
        this(context, host, talkGroup.toByte(), listenGroup.toByte(), log)

    /** seq < 0 : fin du message. */
    private class Frame(val seq: Int, val opus: ByteArray)

    private val server by lazy { InetSocketAddress(host, SERVER_PORT) }
    private val socket = DatagramSocket()
    private val senderId = System.nanoTime().toInt()
    private val incoming = LinkedBlockingQueue<Frame>()
    private val answers = LinkedBlockingQueue<Byte>()
    private val wifiLock = (context.applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager)
        .createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "radiotest")

    @Volatile private var open = true
    @Volatile private var talking = false
    @Volatile private var releasedAt = 0L
    private var talker: Thread? = null

    init {
        wifiLock.acquire()
        thread(name = "reception") { receiveLoop() }
        thread(name = "presence") { joinLoop() }
        thread(name = "lecture") { playLoop() }
    }

    /** PTT enfoncé : demande la parole et ouvre le micro sans attendre la réponse. */
    fun talk() {
        if (talker?.isAlive == true) return log("Deja en emission")
        talking = true
        talker = thread(name = "emission") {
            val rec = newRecord(MediaRecorder.AudioSource.VOICE_COMMUNICATION)
            try {
                rec.startRecording()
                val level = VoiceLevel()
                var peakIn = 0
                var peakOut = 0
                val tail = TailProbe()
                transmit { pcm ->
                    val complete = rec.read(pcm, 0, pcm.size) == pcm.size
                    tail.add(pcm)
                    peakIn = maxOf(peakIn, peak(pcm, pcm.size))
                    level.apply(pcm)
                    peakOut = maxOf(peakOut, peak(pcm, pcm.size))
                    complete
                }
                log("Niveau micro: pic $peakIn, envoye $peakOut")
                // Deux trames de plus, jamais envoyées, pour situer le clic du bouton.
                repeat(2) {
                    val pcm = ShortArray(PACKET_SAMPLES)
                    if (rec.read(pcm, 0, pcm.size) == pcm.size) tail.add(pcm)
                }
                log("Fin: ${tail.describe(releasedAt)}")
            } catch (e: IllegalStateException) {
                log("Emission KO: ${e.message}")
            } finally {
                rec.release()
            }
        }
    }

    /** Peut être appelé plusieurs fois pour un même relâchement : seul le premier compte. */
    fun stopTalking() {
        if (!talking) return
        releasedAt = System.nanoTime()
        talking = false
    }

    /**
     * Demande la parole puis envoie ce que [fill] fournit, par trames de 60 ms,
     * jusqu'à [stopTalking]. Les trames produites avant l'accord sont gardées.
     */
    fun transmit(fill: (ShortArray) -> Boolean) {
        val askedAt = System.nanoTime()
        answers.clear()
        send(Wire.REQUEST, talkGroup)
        var granted = false
        var seq = 0
        var encodeNs = 0L
        val waiting = ArrayList<ByteArray>()
        OpusEncoder(RATE, BITRATE).use { encoder ->
            val pcm = ShortArray(PACKET_SAMPLES)
            while (talking && open && fill(pcm)) {
                val t = System.nanoTime()
                waiting.add(encoder.encode(pcm))
                val spent = System.nanoTime() - t
                encodeNs += spent
                val hold = HOLD_MS - spent / 1_000_000
                if (hold > 0) Thread.sleep(hold)
                if (!talking) break // relâché entre-temps : cette trame contient le clic
                if (!granted) {
                    val answer: Byte? = answers.poll()
                    when (answer) {
                        Wire.GRANTED -> {
                            granted = true
                            log("Parole accordee")
                        }
                        Wire.DENIED -> return log("Parole refusee")
                        else -> {
                            if (System.nanoTime() - askedAt > 2_000_000_000L) return log("Serveur muet")
                            send(Wire.REQUEST, talkGroup) // la demande a pu se perdre
                            continue
                        }
                    }
                }
                waiting.forEach { send(Wire.VOICE, talkGroup, seq++, it) }
                waiting.clear()
            }
        }
        if (granted) send(Wire.RELEASE, talkGroup)
        if (seq > 0) log("Emis $seq paquets, encodage %.1f ms".format(encodeNs / 1e6 / seq))
    }

    fun startTalking() { talking = true }

    override fun close() {
        open = false
        talking = false
        socket.close()
        wifiLock.release()
    }

    private fun send(type: Byte, group: Byte, seq: Int = 0, payload: ByteArray = ByteArray(0)) {
        val data = ByteBuffer.allocate(Wire.HEADER + payload.size)
            .put(type).put(group).putInt(senderId).putInt(seq).put(payload).array()
        try {
            socket.send(DatagramPacket(data, data.size, server))
        } catch (e: IOException) {
            if (open) log("Envoi KO: ${e.message}")
        }
    }

    private fun joinLoop() {
        while (open) {
            send(Wire.JOIN, talkGroup)
            if (listenGroup != talkGroup) send(Wire.JOIN, listenGroup)
            Thread.sleep(5000)
        }
    }

    private fun receiveLoop() {
        val packet = DatagramPacket(ByteArray(1500), 1500)
        while (open) {
            try {
                packet.length = 1500
                socket.receive(packet)
            } catch (e: IOException) {
                if (open) log("Reception KO: ${e.message}")
                continue
            }
            if (packet.length < Wire.HEADER) continue
            val b = ByteBuffer.wrap(packet.data, 0, packet.length)
            val type = b.get()
            val group = b.get()
            b.getInt() // émetteur
            val seq = b.getInt()
            when {
                type == Wire.GRANTED || type == Wire.DENIED -> if (group == talkGroup) answers.add(type)
                group != listenGroup -> {}
                type == Wire.VOICE -> incoming.add(Frame(seq, ByteArray(b.remaining()).also { b.get(it) }))
                type == Wire.IDLE -> incoming.add(Frame(-1, ByteArray(0)))
            }
        }
    }

    private fun playLoop() {
        while (open) {
            val first = incoming.poll(1, TimeUnit.SECONDS) ?: continue
            if (first.seq >= 0) playMessage(first)
        }
    }

    /** Joue un message jusqu'au signal de fin, ou 500 ms sans paquet. */
    private fun playMessage(first: Frame) {
        val track = newTrack(PLAY_RATE, fast = true)
        val pcm = ShortArray(PLAY_RATE * PACKET_MS / 1000)
        var expected = first.seq
        var lost = 0
        var received = 0
        var skipped = 0
        // Plus petit nombre de trames en attente sur la fenêtre : s'il reste toujours
        // au moins une trame d'avance, c'est du retard accumulé après une coupure.
        var minWaiting = Int.MAX_VALUE
        var sinceCheck = 0
        try {
            OpusDecoder(PLAY_RATE).use { decoder ->
                fun play(opus: ByteArray?) {
                    val n = decoder.decode(opus, pcm)
                    if (n > 0) track.write(pcm, 0, n)
                }
                Thread.sleep(JITTER_MS)
                track.play()
                var frame: Frame? = first
                while (frame != null && frame.seq >= 0) {
                    if (frame.seq >= expected) { // sinon : en retard ou en double, ignoré
                        while (expected < frame.seq && frame.seq - expected <= 5) {
                            play(null)
                            lost++
                            expected++
                        }
                        minWaiting = minOf(minWaiting, incoming.size)
                        if (++sinceCheck == CATCH_UP_WINDOW) {
                            if (minWaiting >= 1) {
                                decoder.decode(frame.opus, pcm) // décodée mais pas jouée
                                skipped++
                            } else play(frame.opus)
                            sinceCheck = 0
                            minWaiting = Int.MAX_VALUE
                        } else play(frame.opus)
                        received++
                        expected = frame.seq + 1
                    }
                    frame = incoming.poll(500, TimeUnit.MILLISECONDS)
                }
                // Opus prolonge le dernier son, que l'on éteint en 60 ms : pas de coupure nette.
                val n = decoder.decode(null, pcm)
                for (i in 0 until n) pcm[i] = (pcm[i] * (n - i) / n).toShort()
                if (n > 0) track.write(pcm, 0, n)
            }
            track.stop()
            Thread.sleep(200) // laisse le tampon se vider
            log("Recu $received paquets, $lost perdus, $skipped sautes, ${track.underrunCount} coupures")
        } finally {
            track.release()
        }
    }
}

/** Garde les crêtes des dernières trames du micro, par tranches de 10 ms. */
private class TailProbe {
    private val frames = ArrayDeque<Pair<Long, List<Int>>>()

    fun add(pcm: ShortArray) {
        val peaks = pcm.toList().chunked(RATE / 100) { block -> block.maxOf { kotlin.math.abs(it.toInt()) } }
        frames.addLast(System.nanoTime() to peaks)
        if (frames.size > 5) frames.removeFirst()
    }

    /** Pour chaque trame : heure de lecture par rapport au relâchement, « envoyee » ou non, puis crêtes. */
    fun describe(releasedAt: Long) = frames.joinToString(" ") { (at, peaks) ->
        val ms = (at - releasedAt) / 1_000_000
        "[$ms ms${if (ms < -HOLD_MS) " envoyee" else ""}: ${peaks.joinToString(",")}]"
    }
}

/**
 * Latence complète : l'app émet des bips dans le groupe 1 au rythme d'un micro, le
 * correspondant du Mac (parrot -live) les recopie dans le groupe 2, la radio les joue
 * et son propre micro les réentend. Comprend encodage, réseau, réserve et audio.
 */
class VoiceLatency(private val context: Context, private val log: (String) -> Unit) {
    fun run(host: String) {
        val timer = BeepTimer("Bout en bout", log)
        VoiceClient(context, host, talkGroup = 1, listenGroup = 2, log = log).use { client ->
            Thread.sleep(500) // temps de rejoindre les groupes
            client.startTalking()
            val sender = thread {
                val beep = Beep.make(RATE, PACKET_MS)
                var i = 0
                var next = System.nanoTime()
                client.transmit { pcm ->
                    val isBeep = i++ % 17 == 16 // environ un par seconde
                    if (isBeep) beep.copyInto(pcm) else pcm.fill(0)
                    if (isBeep) timer.sentAt = next
                    next += PACKET_MS * 1_000_000L // la trame n'est complète que 60 ms plus tard
                    val wait = (next - System.nanoTime()) / 1_000_000
                    if (wait > 0) Thread.sleep(wait)
                    true
                }
            }
            timer.listen(20, RATE)
            client.stopTalking()
            sender.join()
            Thread.sleep(800)
        }
    }
}
