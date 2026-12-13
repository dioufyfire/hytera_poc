package com.tenezis.radiotest

import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.SocketTimeoutException
import java.nio.ByteBuffer

/**
 * Envoie 100 paquets UDP espacés de 60 ms (taille et rythme de la voix prévue)
 * à un serveur d'écho (echo_udp.py) et mesure aller-retour et pertes.
 */
class UdpLatency(private val log: (String) -> Unit) {
    fun run(host: String, port: Int) {
        val rtts = ArrayList<Double>()
        val total = 100
        try {
            DatagramSocket().use { socket ->
                val address = InetAddress.getByName(host)
                for (seq in 0 until total) {
                    val sent = System.nanoTime()
                    val out = ByteBuffer.allocate(160).putInt(seq).array()
                    socket.send(DatagramPacket(out, out.size, address, port))
                    if (waitFor(socket, seq, sent)) rtts.add((System.nanoTime() - sent) / 1e6)
                    val rest = 60 - (System.nanoTime() - sent) / 1_000_000
                    if (rest > 0) Thread.sleep(rest)
                }
            }
        } catch (e: IOException) {
            return log("UDP KO: ${e.message}")
        }
        if (rtts.isEmpty()) return log("UDP: aucune reponse de $host:$port")
        rtts.sort()
        log("UDP A/R ms: min %.0f med %.0f max %.0f, pertes %d/%d".format(
            rtts.first(), rtts[rtts.size / 2], rtts.last(), total - rtts.size, total))
    }

    /** Attend la réponse au paquet [seq], 1 s maximum, en ignorant les réponses en retard. */
    private fun waitFor(socket: DatagramSocket, seq: Int, sent: Long): Boolean {
        val packet = DatagramPacket(ByteArray(200), 200)
        while (true) {
            val left = 1000 - (System.nanoTime() - sent) / 1_000_000
            if (left <= 0) return false
            socket.soTimeout = left.toInt()
            try { socket.receive(packet) } catch (e: SocketTimeoutException) { return false }
            if (packet.length >= 4 && ByteBuffer.wrap(packet.data).int == seq) return true
        }
    }
}
