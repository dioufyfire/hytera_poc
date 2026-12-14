package com.tenezis.pocpro

import android.media.AudioRecord
import android.util.Log

/**
 * Une prise de parole, du PTT enfoncé au PTT relâché.
 *
 * Le micro s'ouvre dès l'appui. Quand le serveur accorde la parole, un bip invite à parler ;
 * ce qui précède la fin du bip n'est pas envoyé. En attendant, de petits paquets gardent la 4G prête :
 * une radio au repos y envoie sinon ses premières trames avec du retard.
 */
class Talker(
    private val group: Int,
    private val send: (Frame) -> Unit,
    private val keepAwake: () -> Unit,
    private val done: (Result) -> Unit,
) {
    enum class Result { FINISHED, MIC_ERROR }

    @Volatile private var active = true
    @Volatile private var granted = false
    @Volatile private var speaking = false

    /** Vrai quand l'utilisateur peut parler. */
    val isSpeaking get() = speaking

    /** [onReady] est appelé à la fin du bip, sur le thread d'émission. */
    fun start(onReady: () -> Unit) {
        Thread({ done(run(onReady)) }, "emission").start()
    }

    fun grant() { granted = true }

    fun stop() { active = false }

    private fun run(onReady: () -> Unit): Result {
        val rec = newRecord()
        try {
            if (rec.state != AudioRecord.STATE_INITIALIZED) return Result.MIC_ERROR
            rec.startRecording()
            val pcm = ShortArray(RATE * PACKET_MS / 1000)
            val scrap = ShortArray(RATE / 100)
            var waited = 0
            /** Jette 10 ms de micro. */
            fun skip(): Boolean {
                if (waited++ % AWAKE_EVERY == 0) keepAwake()
                return rec.read(scrap, 0, scrap.size) > 0
            }
            while (active && !granted) if (!skip()) return Result.MIC_ERROR
            if (!active) return Result.FINISHED

            val beep = Thread { Tone.GRANTED.play() }.apply { start() }
            while (active && beep.isAlive) if (!skip()) return Result.MIC_ERROR
            if (!active) return Result.FINISHED
            speaking = true
            onReady()

            val level = VoiceLevel()
            var seq = 0
            OpusEncoder(RATE, BITRATE).use { encoder ->
                while (active) {
                    if (rec.read(pcm, 0, pcm.size) != pcm.size) return Result.MIC_ERROR
                    val readAt = System.nanoTime()
                    level.apply(pcm)
                    val opus = encoder.encode(pcm)
                    val hold = HOLD_MS - (System.nanoTime() - readAt) / 1_000_000
                    if (hold > 0) Thread.sleep(hold)
                    if (!active) break // relâché entre-temps : cette trame contient le clic du bouton
                    send(Frame(Frame.VOICE, group, 0, seq++, opus))
                }
            }
            Log.i(TAG, "emis $seq trames, bruit de fond ${level.quietest.toInt()}, gain ${level.gain.toInt()}")
            return Result.FINISHED
        } catch (e: IllegalStateException) {
            Log.e(TAG, "emission", e)
            return Result.MIC_ERROR
        } finally {
            speaking = false
            rec.release()
        }
    }

    private companion object {
        const val BITRATE = 16000

        // Le bruit du bouton commence environ 60 ms avant que l'app apprenne le relâchement.
        // Chaque trame attend ce délai pour pouvoir être jetée.
        const val HOLD_MS = 40L

        const val AWAKE_EVERY = 4 // toutes les 40 ms environ
    }
}
