package com.tenezis.pocpro

import kotlin.math.abs
import kotlin.math.sqrt

/**
 * Remonte le niveau de la voix avant l'envoi : le micro de la PNC360S est faible
 * (crêtes vers 10 % du maximum), le haut-parleur reste donc discret même à fond.
 *
 * Le gain suit la voix, et les crêtes sont arrondies au lieu d'être coupées net.
 * Garder une instance par message.
 */
class VoiceLevel(
    private val targetRms: Double = 7000.0,
    private val maxGain: Double = 12.0,
) {
    /** Gain actuel, et niveau du passage le plus calme : le bruit de fond avant amplification. */
    var gain = 5.0
        private set
    var quietest = Double.MAX_VALUE
        private set

    /** Traite [pcm] sur place. */
    fun apply(pcm: ShortArray) {
        val block = RATE / 100 // 10 ms
        for (start in pcm.indices step block) {
            val end = minOf(start + block, pcm.size)
            var energy = 0.0
            for (i in start until end) energy += pcm[i].toDouble() * pcm[i]
            val rms = sqrt(energy / (end - start))
            quietest = minOf(quietest, rms)
            val from = gain
            if (rms > SILENCE_RMS) { // pendant les silences, on ne monte pas le bruit de fond
                val wanted = (targetRms / rms).coerceIn(1.0, maxGain)
                gain += (wanted - gain) * (if (wanted < gain) 0.5 else 0.05) // baisse vite, monte lentement
            }
            for (i in start until end) { // transition progressive, sans clic
                val g = from + (gain - from) * (i - start + 1) / (end - start)
                pcm[i] = soften(pcm[i] * g)
            }
        }
    }

    /** Linéaire jusqu'à 70 % du maximum, puis arrondi sans jamais dépasser. */
    private fun soften(x: Double): Short {
        val a = abs(x)
        if (a <= KNEE) return x.toInt().toShort()
        val over = (a - KNEE) / (MAX - KNEE)
        val y = KNEE + (MAX - KNEE) * over / (1 + over)
        return (if (x < 0) -y else y).toInt().toShort()
    }

    private companion object {
        const val SILENCE_RMS = 150.0
        const val MAX = 32767.0
        const val KNEE = MAX * 0.7
    }
}
