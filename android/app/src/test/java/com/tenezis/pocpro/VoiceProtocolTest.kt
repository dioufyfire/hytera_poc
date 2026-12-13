package com.tenezis.pocpro

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class VoiceProtocolTest {
    private val key = ByteArray(16) { it.toByte() }
    private val frame = Frame(Frame.VOICE, 0x0203, 0x04050607, 8, "voix".toByteArray())

    private fun hex(b: ByteArray) = b.joinToString("") { "%02x".format(it) }
    private fun bytes(s: String) = s.chunked(2).map { it.toInt(16).toByte() }.toByteArray()

    /** Mêmes valeurs que TestVecteurs dans server/internal/proto/voice_test.go. */
    @Test fun `le paquet est identique a celui du serveur`() {
        assertEquals(UP, hex(VoiceCipher(key, 42).seal(frame)))
        val received = VoiceCipher(key, 42).open(bytes(DOWN))
        assertNotNull(received)
        assertArrayEquals(frame.encode(), received!!.encode())
    }

    @Test fun `un paquet rejoue ou modifie est refuse`() {
        val cipher = VoiceCipher(key, 42)
        assertNotNull(cipher.open(bytes(DOWN)))
        assertNull(cipher.open(bytes(DOWN)))
        val changed = bytes(DOWN).also { it[20] = (it[20] + 1).toByte() }
        assertNull(VoiceCipher(key, 42).open(changed))
        assertNull(VoiceCipher(key, 43).open(bytes(DOWN)))
        assertNull(VoiceCipher(key, 42).open(bytes(UP))) // mauvais sens
        assertNull(VoiceCipher(key, 42).open(ByteArray(3)))
    }

    @Test fun `la fenetre de rejeu tolere le desordre`() {
        val r = Replay()
        assertFalse(r.accept(0))
        assertTrue(r.accept(1)); assertFalse(r.accept(1))
        assertTrue(r.accept(5)); assertTrue(r.accept(3)); assertFalse(r.accept(3))
        assertTrue(r.accept(200)); assertFalse(r.accept(100)); assertTrue(r.accept(137)); assertFalse(r.accept(136))
    }

    private companion object {
        const val UP = "010000002a0000000000000001a9f90e59b009ea41234271456440bfa99baa77d984901303e28a7b5a316905"
        const val DOWN = "010000002a000000000000000133ca26515abbb97ab4d1de94f93d5f506e7a5a330c3aa9b76d90176d068f14"
    }
}
