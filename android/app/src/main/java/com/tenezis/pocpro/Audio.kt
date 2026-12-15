package com.tenezis.pocpro

import android.annotation.SuppressLint
import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioRecord
import android.media.AudioTrack
import android.media.MediaRecorder
import kotlin.math.PI
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sin

const val RATE = 16000 // micro et encodage
const val PLAY_RATE = 48000 // débit natif du haut-parleur, obligatoire pour la voie rapide
const val PACKET_MS = 60

@SuppressLint("MissingPermission") // accordée par provision.sh ou demandée par MainActivity
fun newRecord(): AudioRecord {
    val min = AudioRecord.getMinBufferSize(RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
    return AudioRecord(
        MediaRecorder.AudioSource.VOICE_COMMUNICATION, RATE,
        AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, max(min, RATE / 50 * 2 * 4),
    )
}

/** Lecture basse latence : environ 150 ms de moins que la voie normale sur la PNC360S. */
fun newTrack(): AudioTrack {
    val min = AudioTrack.getMinBufferSize(PLAY_RATE, AudioFormat.CHANNEL_OUT_MONO, AudioFormat.ENCODING_PCM_16BIT)
    @Suppress("DEPRECATION") // PERFORMANCE_MODE_LOW_LATENCY n'existe qu'à partir d'Android 8
    val attributes = AudioAttributes.Builder()
        .setUsage(AudioAttributes.USAGE_MEDIA)
        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
        .setFlags(AudioAttributes.FLAG_LOW_LATENCY)
        .build()
    val format = AudioFormat.Builder()
        .setSampleRate(PLAY_RATE)
        .setChannelMask(AudioFormat.CHANNEL_OUT_MONO)
        .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
        .build()
    return AudioTrack(attributes, format, min, AudioTrack.MODE_STREAM, AudioManager.AUDIO_SESSION_ID_GENERATE)
}

/** Bips de l'app. [play] bloque jusqu'à la fin du son. */
enum class Tone(private vararg val notes: Pair<Int, Int>) { // fréquence (0 = silence) et durée en ms
    GRANTED(1200 to 90),
    DENIED(400 to 120, 0 to 60, 400 to 120),
    LOST(800 to 100, 500 to 160),
    CALL(900 to 120, 0 to 50, 1300 to 120, 0 to 50, 900 to 120, 0 to 50, 1300 to 120),
    MESSAGE(1500 to 90, 0 to 70, 1500 to 90),
    CALL_ENDED(1300 to 100, 900 to 160),
    SOS_RECEIVED(1000 to 120, 0 to 60, 1400 to 120, 0 to 60, 1800 to 200), // le serveur a notre SOS
    SOS_CLEARED(1400 to 150, 0 to 60, 1000 to 250),
    ASK_ALIVE(1100 to 300, 0 to 150, 1100 to 300, 0 to 150, 1600 to 400), // travailleur isolé : appuyez
    ALARM(*Array(8) { (if (it % 2 == 0) 1800 else 1200) to 250 }); // SOS d'une autre radio

    fun play() {
        val track = newTrack()
        try {
            track.play()
            for ((frequency, ms) in notes) {
                val pcm = samples(frequency, ms)
                track.write(pcm, 0, pcm.size)
            }
            track.stop()
            Thread.sleep(OUTPUT_DELAY_MS + notes.last().second)
        } finally {
            track.release()
        }
    }

    private fun samples(frequency: Int, ms: Int): ShortArray {
        val n = PLAY_RATE * ms / 1000
        val fade = PLAY_RATE / 200 // 5 ms, évite les clics
        return ShortArray(n) {
            val volume = min(1.0, min(it, n - it).toDouble() / fade)
            (sin(2 * PI * frequency * it / PLAY_RATE) * 12000 * volume).toInt().toShort()
        }
    }

    private companion object {
        const val OUTPUT_DELAY_MS = 80L // tampon de lecture
    }
}
