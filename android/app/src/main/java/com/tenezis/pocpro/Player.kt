package com.tenezis.pocpro

import android.media.AudioTrack
import android.os.SystemClock
import android.util.Log
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit

/** Joue la voix reçue, un message à la fois. */
class Player : Playout.Source {
    private val incoming = LinkedBlockingQueue<Frame>()
    @Volatile private var open = true
    @Volatile private var ending = false // le serveur a annoncé la fin, il reste les derniers paquets
    @Volatile private var announcedAt = 0L // le serveur a annoncé l'orateur
    private val playout = Playout(this)

    init {
        Thread({
            while (open) {
                val first = incoming.poll(1, TimeUnit.SECONDS) ?: continue
                try {
                    var next: Frame? = first
                    while (next != null && open) next = playMessage(next)
                } catch (e: IllegalStateException) {
                    Log.e(TAG, "lecture", e)
                }
            }
        }, "lecture").start()
    }

    fun add(frame: Frame) { incoming.add(frame) }

    fun speakerChanged() {
        ending = false
        announcedAt = SystemClock.elapsedRealtime()
    }

    fun speakerDone() { ending = true }

    fun close() { open = false }

    override fun poll(ms: Long): Frame? = incoming.poll(ms, TimeUnit.MILLISECONDS)
    override fun waiting() = incoming.size
    override fun ending() = ending || !open
    override fun sleep(ms: Long) = Thread.sleep(ms)

    private fun playMessage(first: Frame): Frame? {
        val startMs = SystemClock.elapsedRealtime() - announcedAt
        val track = newTrack()
        val stats = Playout.Stats()
        try {
            val following = OpusDecoder(PLAY_RATE).use { playout.play(first, Speaker(track), it::decode, stats) }
            track.stop()
            if (following == null) Thread.sleep(100) // laisse le tampon se vider
            Log.i(
                TAG, "recu ${stats.received} trames, ${stats.lost} perdues, ${stats.filled} retards combles, " +
                    "${stats.caughtUpMs} ms rattrapees, depart apres $startMs ms, ${track.underrunCount} coupures, reserve ${playout.reserveMs} ms",
            )
            return following
        } finally {
            track.release()
        }
    }

    private class Speaker(private val track: AudioTrack) : Playout.Output {
        private var written = 0L

        override fun start() = track.play()

        override fun write(pcm: ShortArray, samples: Int) {
            val n = track.write(pcm, 0, samples) // bloque tant que le tampon est plein
            if (n > 0) written += n
        }

        override fun pendingMs(): Int {
            val played = track.playbackHeadPosition.toLong() and 0xffffffffL
            return ((written - played) * 1000 / PLAY_RATE).toInt()
        }
    }
}
