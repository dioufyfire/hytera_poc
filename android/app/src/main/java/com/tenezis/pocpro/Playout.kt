package com.tenezis.pocpro

/**
 * Enchaîne les trames reçues en un son continu, même quand le réseau les livre irrégulièrement.
 *
 * En 4G, une trame peut arriver plusieurs centaines de millisecondes après la précédente. Deux moyens
 * évitent alors les trous, qui s'entendent comme un grésillement :
 * - une réserve jouée en retard, qui grandit après une irrégularité et diminue quand tout va bien ;
 * - si la réserve s'épuise, Opus prolonge le dernier son en attendant la suite.
 *
 * Garder une instance par radio : la réserve apprise sert aux messages suivants. Un seul thread.
 */
class Playout(private val source: Source) {
    /** Ce qui entoure la lecture. Remplacé par une simulation dans les tests. */
    interface Source {
        /** Trame reçue suivante, ou null après [ms] millisecondes. */
        fun poll(ms: Long): Frame?

        /** Nombre de trames reçues en attente. */
        fun waiting(): Int

        /** Vrai si l'orateur a fini ou si la lecture doit s'arrêter : il ne reste que les derniers paquets. */
        fun ending(): Boolean

        fun sleep(ms: Long)
    }

    interface Output {
        /** Durée de son déjà donnée et pas encore jouée, en ms. */
        fun pendingMs(): Int
        fun start()
        fun write(pcm: ShortArray, samples: Int)
    }

    fun interface Decoder {
        /** Décode un paquet, ou prolonge le dernier son si [packet] est null. Renvoie le nombre d'échantillons. */
        fun decode(packet: ByteArray?, out: ShortArray): Int
    }

    class Stats(var received: Int = 0, var lost: Int = 0, var filled: Int = 0, var skipped: Int = 0)

    /** Réserve visée, en ms. */
    var reserveMs = MIN_RESERVE_MS
        private set

    /** Joue un message. Renvoie la première trame de l'orateur suivant s'il a déjà commencé. */
    fun play(first: Frame, out: Output, decoder: Decoder, stats: Stats = Stats()): Frame? {
        val pcm = ShortArray(FRAME)
        val skippedPcm = ShortArray(FRAME)
        var expected = first.seq
        var fillers = 0 // trames inventées depuis la dernière vraie
        var skip = false
        var minAhead = Int.MAX_VALUE
        var sinceCheck = 0

        fun write(opus: ByteArray?, shape: (Int) -> Float = { 1f }) {
            val n = decoder.decode(opus, pcm)
            if (n <= 0) return
            for (i in 0 until n) pcm[i] = (pcm[i] * shape(i)).toInt().toShort()
            out.write(pcm, n)
        }

        source.sleep(reserveMs.toLong())
        out.start()
        var frame: Frame = first
        while (true) {
            if (frame.speaker != first.speaker || frame.seq < expected - NEW_MESSAGE_GAP) return frame
            if (frame.seq >= expected) { // sinon : déjà remplacée, trop tard pour la jouer
                val gap = frame.seq - expected
                if (fillers > 0) { // la suite est arrivée trop tard : il fallait plus de réserve
                    stats.filled++
                    reserveMs = minOf(reserveMs + GROW_MS, MAX_RESERVE_MS)
                }
                if (gap <= MAX_GAP) {
                    stats.lost += gap
                    repeat(gap - fillers) { write(null) } // les trames inventées ont déjà pris leur place
                }
                if (skip) { // rattrape un retard : on passe une trame, en fondu pour ne pas claquer
                    val n = decoder.decode(frame.opus, skippedPcm)
                    stats.skipped++
                    skip = false
                    val next = source.poll(0)
                    if (next != null && next.speaker == frame.speaker && next.seq == frame.seq + 1) {
                        stats.received++
                        frame = next
                        val m = decoder.decode(frame.opus, pcm)
                        for (i in 0 until minOf(n, m, FADE)) {
                            pcm[i] = ((skippedPcm[i] * (FADE - i) + pcm[i] * i) / FADE).toShort()
                        }
                        if (m > 0) out.write(pcm, m)
                    } else { // rien à mettre à la place : on la joue
                        stats.skipped--
                        if (n > 0) out.write(skippedPcm, n)
                        if (next != null) {
                            stats.received++
                            expected = frame.seq + 1
                            fillers = 0
                            frame = next
                            continue
                        }
                    }
                } else {
                    val afterSilence = fillers > 1
                    write(frame.opus) { if (afterSilence && it < FADE) it.toFloat() / FADE else 1f }
                }
                stats.received++
                expected = frame.seq + 1
                fillers = 0

                minAhead = minOf(minAhead, out.pendingMs() + source.waiting() * PACKET_MS)
                if (++sinceCheck == CHECK_FRAMES) {
                    skip = minAhead > reserveMs + 2 * PACKET_MS
                    sinceCheck = 0
                    minAhead = Int.MAX_VALUE
                }
            }

            // Attend la suite, en prolongeant le son si la réserve s'épuise.
            var waited = 0L
            var next = source.poll(0)
            while (next == null) {
                val ending = source.ending()
                if (waited >= if (ending) maxOf(LAST_PACKETS_MS, reserveMs + 100L) else SILENCE_MS) break
                if (out.pendingMs() <= LOW_MS) {
                    // La première prolonge la voix, la suivante s'éteint, puis silence. En fin de message, elle s'éteint tout de suite.
                    val fading = if (ending) 0 else 1
                    val rank = fillers++
                    write(null) { if (rank < fading) 1f else if (rank == fading) (FRAME - it).toFloat() / FRAME else 0f }
                }
                next = source.poll(POLL_MS)
                waited += POLL_MS
            }
            if (next == null) break
            frame = next
        }
        if (fillers == 0) write(null) { (FRAME - it).toFloat() / FRAME } // pas de coupure nette
        if (stats.filled == 0) reserveMs = maxOf(reserveMs - SHRINK_MS, MIN_RESERVE_MS)
        return null
    }

    companion object {
        const val MIN_RESERVE_MS = 60
        const val MAX_RESERVE_MS = 300
        private const val GROW_MS = 60
        private const val SHRINK_MS = 20 // par message sans irrégularité
        private const val LOW_MS = 25 // sous cette réserve, il faut écrire sans attendre
        private const val POLL_MS = 5L
        private const val FRAME = PLAY_RATE * PACKET_MS / 1000
        private const val FADE = PLAY_RATE / 100 // 10 ms
        private const val CHECK_FRAMES = 8 // environ 0,5 s
        private const val SILENCE_MS = 500L
        private const val LAST_PACKETS_MS = 160L
        private const val MAX_GAP = 5
        private const val NEW_MESSAGE_GAP = 10 // retour en arrière du numéro : même orateur, nouveau message
    }
}
