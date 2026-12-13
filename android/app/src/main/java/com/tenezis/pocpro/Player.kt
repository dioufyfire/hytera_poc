package com.tenezis.pocpro

import android.util.Log
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit

/** Joue la voix reçue, un message à la fois. */
class Player {
    private val incoming = LinkedBlockingQueue<Frame>()
    @Volatile private var open = true
    @Volatile private var ending = false // le serveur a annoncé la fin, il reste les derniers paquets

    init {
        Thread({
            while (open) {
                val first = incoming.poll(1, TimeUnit.SECONDS) ?: continue
                try {
                    var next: Frame? = first
                    while (next != null) next = playMessage(next)
                } catch (e: IllegalStateException) {
                    Log.e(TAG, "lecture", e)
                }
            }
        }, "lecture").start()
    }

    fun add(frame: Frame) { incoming.add(frame) }

    fun speakerChanged() { ending = false }

    fun speakerDone() { ending = true }

    fun close() { open = false }

    /** Joue un message. Renvoie la première trame de l'orateur suivant s'il a déjà commencé. */
    private fun playMessage(first: Frame): Frame? {
        val track = newTrack()
        val pcm = ShortArray(PLAY_RATE * PACKET_MS / 1000)
        var expected = first.seq
        var received = 0
        var lost = 0
        var following: Frame? = null
        // Plus petit nombre de trames en attente sur la fenêtre : s'il en reste toujours au moins
        // une d'avance, c'est du retard accumulé après une coupure du réseau, à rattraper.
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
                while (frame != null && open) {
                    if (frame.speaker != first.speaker || frame.seq < expected - NEW_MESSAGE_GAP) {
                        following = frame
                        break
                    }
                    if (frame.seq >= expected) { // sinon : en retard, trop tard pour la jouer
                        while (expected < frame.seq && frame.seq - expected <= 5) {
                            play(null) // Opus comble le trou
                            lost++
                            expected++
                        }
                        minWaiting = minOf(minWaiting, incoming.size)
                        sinceCheck++
                        if (sinceCheck == CATCH_UP_WINDOW && minWaiting >= 1) decoder.decode(frame.opus, pcm)
                        else play(frame.opus)
                        if (sinceCheck == CATCH_UP_WINDOW) {
                            sinceCheck = 0
                            minWaiting = Int.MAX_VALUE
                        }
                        received++
                        expected = frame.seq + 1
                    }
                    frame = next()
                }
                // Opus prolonge le dernier son, que l'on éteint en 60 ms : pas de coupure nette.
                val n = decoder.decode(null, pcm)
                for (i in 0 until n) pcm[i] = (pcm[i] * (n - i) / n).toShort()
                if (n > 0) track.write(pcm, 0, n)
            }
            track.stop()
            if (following == null) Thread.sleep(100) // laisse le tampon se vider
            Log.i(TAG, "recu $received trames, $lost perdues, ${track.underrunCount} coupures")
        } finally {
            track.release()
        }
        return following
    }

    /** Trame suivante, ou null quand le message est fini. */
    private fun next(): Frame? {
        var waited = 0L
        while (waited < if (ending) LAST_PACKETS_MS else SILENCE_MS) {
            incoming.poll(20, TimeUnit.MILLISECONDS)?.let { return it }
            waited += 20
        }
        return null
    }

    private companion object {
        const val JITTER_MS = 60L // réserve avant lecture
        const val CATCH_UP_WINDOW = 8 // trames, environ 0,5 s
        const val SILENCE_MS = 500L
        const val LAST_PACKETS_MS = 160L
        const val NEW_MESSAGE_GAP = 10 // retour en arrière du numéro : même orateur, nouveau message
    }
}
