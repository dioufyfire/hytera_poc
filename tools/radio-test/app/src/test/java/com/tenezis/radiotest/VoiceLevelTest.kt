package com.tenezis.radiotest

import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.sin
import kotlin.math.sqrt

class VoiceLevelTest {
    /** Une seconde de 300 Hz traitée par trames de 60 ms ; renvoie la dernière trame. */
    private fun lastFrame(amplitude: Int): ShortArray {
        val level = VoiceLevel()
        var frame = ShortArray(0)
        for (k in 0 until 17) {
            frame = ShortArray(960) { (amplitude * sin(2 * PI * 300 * (it + k * 960) / RATE)).toInt().toShort() }
            level.apply(frame)
        }
        return frame
    }

    private fun rms(pcm: ShortArray) = sqrt(pcm.sumOf { it.toDouble() * it } / pcm.size)

    @Test fun `une voix faible atteint le niveau vise`() = assertTrue(rms(lastFrame(1500)) in 6000.0..8000.0)

    @Test fun `une voix forte ne sature pas`() {
        val frame = lastFrame(32000)
        assertTrue(frame.maxOf { abs(it.toInt()) } < 32767)
        assertTrue(rms(frame) > 15000)
    }

    @Test fun `le bruit de fond n'est pas pousse au maximum`() = assertTrue(rms(lastFrame(50)) < 250)
}
