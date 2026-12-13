package com.tenezis.radiotest

import android.annotation.SuppressLint
import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioRecord
import android.media.AudioTrack
import android.media.MediaRecorder
import kotlin.concurrent.thread
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.max
import kotlin.math.sin
import kotlin.math.sqrt

/** 16 kHz mono 16 bits : le format prévu pour la voix Opus. */
const val RATE = 16000
private const val FRAME = RATE / 50 // 20 ms

@SuppressLint("MissingPermission")
fun newRecord(source: Int, rate: Int = RATE): AudioRecord {
    val min = AudioRecord.getMinBufferSize(rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
    return AudioRecord(source, rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, max(min, rate / 50 * 2 * 4))
}

/** [fast] demande la voie basse latence d'Android, utile seulement au débit natif (48 kHz). */
fun newTrack(rate: Int = RATE, fast: Boolean = false): AudioTrack {
    val min = AudioTrack.getMinBufferSize(rate, AudioFormat.CHANNEL_OUT_MONO, AudioFormat.ENCODING_PCM_16BIT)
    val attributes = AudioAttributes.Builder()
        .setUsage(AudioAttributes.USAGE_MEDIA)
        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
    @Suppress("DEPRECATION") // PERFORMANCE_MODE_LOW_LATENCY n'existe qu'à partir d'Android 8
    if (fast) attributes.setFlags(AudioAttributes.FLAG_LOW_LATENCY)
    val format = AudioFormat.Builder()
        .setSampleRate(rate)
        .setChannelMask(AudioFormat.CHANNEL_OUT_MONO)
        .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
        .build()
    return AudioTrack(attributes.build(), format, min, AudioTrack.MODE_STREAM, AudioManager.AUDIO_SESSION_ID_GENERATE)
}

private fun peak(buf: ShortArray, n: Int): Int = (0 until n).maxOfOrNull { abs(buf[it].toInt()) } ?: 0

/** Enregistre tant que la touche PTT est tenue, puis rejoue : valide micro et haut-parleur. */
class VoiceLoop(private val log: (String) -> Unit) {
    @Volatile private var recording = false
    private var worker: Thread? = null

    fun startRecording() {
        if (worker?.isAlive == true) return log("Audio occupe")
        recording = true
        val pressedAt = System.nanoTime()
        worker = thread {
            val chunks = ArrayList<ShortArray>()
            val rec = newRecord(MediaRecorder.AudioSource.VOICE_COMMUNICATION)
            try {
                rec.startRecording()
                var loudest = 0
                while (recording && chunks.size < 50 * 30) { // 30 s maximum
                    val buf = ShortArray(FRAME)
                    val n = rec.read(buf, 0, FRAME)
                    if (n <= 0) return@thread log("Micro KO: $n")
                    if (chunks.isEmpty()) log("Micro pret en ${(System.nanoTime() - pressedAt) / 1_000_000} ms")
                    loudest = max(loudest, peak(buf, n))
                    chunks.add(buf.copyOf(n))
                }
                log("Enregistre ${chunks.size * 20} ms, pic $loudest")
            } catch (e: IllegalStateException) {
                return@thread log("Micro KO: ${e.message}")
            } finally {
                rec.release()
            }
            play(chunks)
        }
    }

    /** Au relâchement de la touche : l'enregistrement s'arrête et la lecture suit. */
    fun playBack() { recording = false }

    fun stop() { recording = false }

    private fun play(chunks: List<ShortArray>) {
        val track = newTrack()
        try {
            track.play()
            chunks.forEach { track.write(it, 0, it.size) }
            track.stop()
            Thread.sleep(300) // laisse le tampon se vider
            log("Lecture finie")
        } finally {
            track.release()
        }
    }
}

/** Bip de 1 kHz et sa détection dans un enregistrement. */
object Beep {
    fun make(rate: Int, ms: Int) = ShortArray(rate * ms / 1000) {
        (sin(2 * PI * 1000 * it / rate) * 28000).toInt().toShort()
    }

    /** Vrai si le bloc contient surtout du 1 kHz (algorithme de Goertzel), pour ignorer le bruit. */
    fun isIn(block: ShortArray, n: Int, rate: Int): Boolean {
        val coeff = 2 * cos(2 * PI * 1000 / rate)
        var s1 = 0.0
        var s2 = 0.0
        var energy = 0.0
        for (i in 0 until n) {
            val x = block[i].toDouble()
            val s0 = x + coeff * s1 - s2
            s2 = s1
            s1 = s0
            energy += x * x
        }
        val tone = (s1 * s1 + s2 * s2 - coeff * s1 * s2) * 2 / n // énergie portée par le 1 kHz
        return sqrt(energy / n) > 150 && tone > 0.6 * energy
    }
}

/**
 * Écoute le micro pendant [seconds] et mesure le délai entre chaque bip émis
 * ([sentAt], horodatage nanoTime du dernier bip) et son arrivée, à 10 ms près.
 */
class BeepTimer(private val name: String, private val log: (String) -> Unit) {
    @Volatile var sentAt = 0L

    fun listen(seconds: Int, rate: Int) {
        val rec = newRecord(MediaRecorder.AudioSource.MIC, rate)
        val results = ArrayList<Long>()
        try {
            rec.startRecording()
            val block = ShortArray(rate / 100)
            val end = System.nanoTime() + seconds * 1_000_000_000L
            var handled = 0L
            while (System.nanoTime() < end) {
                val n = rec.read(block, 0, block.size)
                if (n <= 0) return log("Micro KO: $n")
                val now = System.nanoTime()
                val sent = sentAt
                if (sent == 0L || sent == handled || !Beep.isIn(block, n, rate)) continue
                handled = sent
                results.add((now - sent) / 1_000_000 - n * 1000L / rate)
            }
        } finally {
            rec.release()
        }
        if (results.isEmpty()) return log("$name: bip non entendu")
        log("$name mesures: $results")
        results.sort()
        log("$name ms: min ${results.first()} med ${results[results.size / 2]} max ${results.last()} (${results.size} bips)")
    }
}

/** Latence audio seule : le bip sort du haut-parleur et revient par le micro. Volume haut. */
class AudioLatency(private val log: (String) -> Unit) {
    @Volatile private var running = true

    fun run(rate: Int, fast: Boolean) {
        val timer = BeepTimer("Audio $rate Hz${if (fast) " rapide" else ""}", log)
        val player = thread {
            val track = newTrack(rate, fast)
            log("Tampon lecture ${track.bufferSizeInFrames * 1000 / rate} ms")
            val silence = ShortArray(rate / 50)
            val beep = Beep.make(rate, 40)
            track.play()
            var i = 0
            while (running) {
                if (i++ % 50 == 25) { // un bip par seconde
                    timer.sentAt = System.nanoTime()
                    track.write(beep, 0, beep.size)
                } else track.write(silence, 0, silence.size)
            }
            track.release()
        }
        try {
            timer.listen(13, rate)
        } finally {
            running = false
            player.join()
        }
    }
}
