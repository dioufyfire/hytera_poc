package com.tenezis.pocpro

import java.nio.ByteBuffer
import java.security.GeneralSecurityException
import javax.crypto.Cipher
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec

// Format décrit dans docs/PROTOCOLE.md, identique à server/internal/proto/voice.go.

/** Trame de 60 ms d'Opus, ou hello UDP. */
class Frame(val kind: Byte, val group: Int, val speaker: Int, val seq: Int, val opus: ByteArray) {
    fun encode(): ByteArray = ByteBuffer.allocate(HEADER + opus.size)
        .put(kind).putShort(group.toShort()).putInt(speaker).putInt(seq).put(opus).array()

    companion object {
        const val HELLO: Byte = 0
        const val VOICE: Byte = 1
        const val MAX_OPUS = 1000
        const val HEADER = 11

        fun decode(data: ByteArray): Frame? {
            if (data.size !in HEADER..HEADER + MAX_OPUS) return null
            val b = ByteBuffer.wrap(data)
            return Frame(b.get(), b.getShort().toInt() and 0xFFFF, b.getInt(), b.getInt(), data.copyOfRange(HEADER, data.size))
        }
    }
}

/** Chiffrement AES-128-GCM des paquets UDP d'une session. */
class VoiceCipher(key: ByteArray, private val session: Int) {
    private val key = SecretKeySpec(key, "AES")
    private var counter = 0L
    private val replay = Replay()

    @Synchronized
    fun seal(frame: Frame, direction: Byte = TO_SERVER): ByteArray {
        counter++
        val header = ByteBuffer.allocate(HEADER).put(VERSION).putInt(session).putLong(counter).array()
        val cipher = cipher(Cipher.ENCRYPT_MODE, direction, counter, header)
        return header + cipher.doFinal(frame.encode())
    }

    /** Vérifie et déchiffre un paquet du serveur. Null s'il est invalide ou déjà vu. */
    @Synchronized
    fun open(packet: ByteArray): Frame? {
        if (packet.size < HEADER) return null
        val b = ByteBuffer.wrap(packet)
        if (b.get() != VERSION || b.getInt() != session) return null
        val counter = b.getLong()
        val plain = try {
            cipher(Cipher.DECRYPT_MODE, TO_DEVICE, counter, packet.copyOf(HEADER))
                .doFinal(packet, HEADER, packet.size - HEADER)
        } catch (e: GeneralSecurityException) {
            return null
        }
        return if (replay.accept(counter)) Frame.decode(plain) else null
    }

    private fun cipher(mode: Int, direction: Byte, counter: Long, header: ByteArray): Cipher {
        val nonce = ByteBuffer.allocate(12).put(direction).put(ByteArray(3)).putLong(counter).array()
        return Cipher.getInstance("AES/GCM/NoPadding").apply {
            init(mode, key, GCMParameterSpec(128, nonce))
            updateAAD(header)
        }
    }

    companion object {
        const val HEADER = 13
        const val MAX_PACKET = HEADER + Frame.HEADER + Frame.MAX_OPUS + 16
        private const val VERSION: Byte = 1
        const val TO_SERVER: Byte = 1
        const val TO_DEVICE: Byte = 2
    }
}

/** Refuse les paquets déjà vus, en tolérant un désordre de 64 paquets. */
class Replay {
    private var max = 0L
    private var seen = 0L // bit i : le compteur max-i a été vu

    fun accept(counter: Long): Boolean {
        if (counter <= 0) return false
        if (counter > max) {
            val shift = counter - max
            seen = if (shift >= 64) 1L else (seen shl shift.toInt()) or 1L
            max = counter
            return true
        }
        val back = max - counter
        if (back >= 64 || seen and (1L shl back.toInt()) != 0L) return false
        seen = seen or (1L shl back.toInt())
        return true
    }
}
