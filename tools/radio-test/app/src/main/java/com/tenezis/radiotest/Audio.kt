package com.tenezis.radiotest

import android.annotation.SuppressLint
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
private fun newRecord(source: Int): AudioRecord {
    val min = AudioRecord.getMinBufferSize(RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
    return AudioRecord(source, RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, max(min, FRAME * 4))
}

@Suppress("DEPRECATION")
private fun newTrack(): AudioTrack {
    val min = AudioTrack.getMinBufferSize(RATE, AudioFormat.CHANNEL_OUT_MONO, AudioFormat.ENCODING_PCM_16BIT)
    return AudioTrack(
        AudioManager.STREAM_MUSIC, RATE, AudioFormat.CHANNEL_OUT_MONO,
        AudioFormat.ENCODING_PCM_16BIT, max(min, FRAME * 4), AudioTrack.MODE_STREAM,
    )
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

/**
 * Latence audio aller-retour : un bip sort du haut-parleur et revient par le micro.
 * Mesure le temps entre l'écriture du bip et sa disponibilité pour l'app,
 * tampons compris. À lancer dans une pièce calme, volume haut.
 */
class AudioLatency(private val log: (String) -> Unit) {
    @Volatile private var writtenAt = 0L
    @Volatile private var running = true

    fun run() {
        val rec = newRecord(MediaRecorder.AudioSource.MIC)
        val track = newTrack()
        val silence = ShortArray(FRAME)
        val beep = ShortArray(FRAME * 2) { (sin(2 * PI * 1000 * it / RATE) * 28000).toInt().toShort() }
        val results = ArrayList<Long>()
        try {
            rec.startRecording()
            track.play()
            val player = thread {
                var i = 0
                while (running) {
                    if (i++ % 50 == 25) { // un bip par seconde
                        writtenAt = System.nanoTime()
                        track.write(beep, 0, beep.size)
                    } else track.write(silence, 0, FRAME)
                }
            }
            val block = ShortArray(RATE / 100) // 10 ms = précision de la mesure
            val start = System.nanoTime()
            var handled = 0L
            while (System.nanoTime() - start < 16_000_000_000L) {
                val n = rec.read(block, 0, block.size)
                if (n <= 0) { log("Micro KO: $n"); break }
                val now = System.nanoTime()
                val sent = writtenAt
                if (sent == 0L || sent == handled || !isBeep(block, n)) continue
                handled = sent
                results.add((now - sent) / 1_000_000 - n * 1000L / RATE)
            }
            running = false
            player.join()
        } catch (e: IllegalStateException) {
            log("Audio KO: ${e.message}")
        } finally {
            running = false
            rec.release()
            track.release()
        }
        if (results.isEmpty()) return log("Latence: bip non entendu")
        log("Mesures: $results")
        results.sort()
        log("Latence audio A/R ms: min ${results.first()} med ${results[results.size / 2]} max ${results.last()} (${results.size} bips)")
    }

    /** Vrai si le bloc contient surtout du 1 kHz (algorithme de Goertzel), pour ignorer le bruit. */
    private fun isBeep(block: ShortArray, n: Int): Boolean {
        val coeff = 2 * cos(2 * PI * 1000 / RATE)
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
