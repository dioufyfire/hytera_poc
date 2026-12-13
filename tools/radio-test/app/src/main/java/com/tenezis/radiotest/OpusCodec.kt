package com.tenezis.radiotest

private val library = System.loadLibrary("voicecodec")

/** Encode des trames mono de 60 ms. À utiliser depuis un seul thread, puis [close]. */
class OpusEncoder(rate: Int, bitrate: Int) : AutoCloseable {
    private val handle: Long

    init {
        library
        handle = create(rate, bitrate)
        check(handle != 0L) { "encodeur Opus indisponible" }
    }

    fun encode(pcm: ShortArray): ByteArray = checkNotNull(encode(handle, pcm)) { "encodage Opus impossible" }
    override fun close() = destroy(handle)

    private external fun create(rate: Int, bitrate: Int): Long
    private external fun encode(handle: Long, pcm: ShortArray): ByteArray?
    private external fun destroy(handle: Long)
}

/** Décode des trames mono. Un paquet null signale une perte : Opus comble le trou. */
class OpusDecoder(rate: Int) : AutoCloseable {
    private val handle: Long

    init {
        library
        handle = create(rate)
        check(handle != 0L) { "decodeur Opus indisponible" }
    }

    /** Renvoie le nombre d'échantillons écrits dans [out], négatif si le paquet est invalide. */
    fun decode(packet: ByteArray?, out: ShortArray): Int = decode(handle, packet, out)
    override fun close() = destroy(handle)

    private external fun create(rate: Int): Long
    private external fun decode(handle: Long, packet: ByteArray?, out: ShortArray): Int
    private external fun destroy(handle: Long)
}
