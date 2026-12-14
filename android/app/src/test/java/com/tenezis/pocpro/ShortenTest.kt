package com.tenezis.pocpro

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.sin

class ShortenTest {
    private val frame = PLAY_RATE * PACKET_MS / 1000

    @Test
    fun memeHauteurSansClic() {
        for (hertz in listOf(80, 120, 200, 310)) {
            val pcm = ShortArray(frame) { (10000 * sin(2 * PI * hertz * it / PLAY_RATE)).toInt().toShort() }
            val steepest = (1 until frame).maxOf { abs(pcm[it] - pcm[it - 1]) }
            val n = shorten(pcm, frame)
            assertTrue("$hertz Hz : $n", frame - n in PLAY_RATE * 15 / 1000..PLAY_RATE * 30 / 1000)
            assertTrue("$hertz Hz : saut", (1 until n).maxOf { abs(pcm[it] - pcm[it - 1]) } <= steepest * 1.3)
            val crossings = (1 until n).count { pcm[it - 1] < 0 && pcm[it] >= 0 }
            assertEquals("$hertz Hz", hertz * n / PLAY_RATE.toDouble(), crossings.toDouble(), 1.1)
        }
    }

    @Test
    fun silenceEtSonCourt() {
        assertTrue(shorten(ShortArray(frame), frame) < frame)
        assertEquals(1000, shorten(ShortArray(frame), 1000))
    }
}
