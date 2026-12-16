package com.tenezis.pocpro

import android.util.Log
import okhttp3.OkHttpClient
import okhttp3.Request
import java.nio.ByteBuffer

/**
 * Rejoue des messages manqués, un par un, sur son propre thread. Chaque message est téléchargé au moment de le
 * jouer (environ 20 Ko pour 10 secondes) : rien ne passe sur le réseau tant que personne ne demande à écouter.
 *
 * [stop] coupe la lecture dès la trame suivante, pour laisser passer la voix en direct.
 */
class MissedPlayer(
    private val client: OkHttpClient,
    private val config: Config,
    private val messages: List<MissedMessage>,
    /** Début d'un message. */
    private val onStart: (MissedMessage) -> Unit,
    /** Message joué en entier, ou introuvable : il ne sera pas reproposé. */
    private val onDone: (MissedMessage) -> Unit,
    /** Fin de la lecture ; [stopped] si elle a été coupée. */
    private val onFinished: (stopped: Boolean) -> Unit,
) {
    @Volatile private var stopped = false

    fun start() {
        Thread({
            try {
                for (m in messages) {
                    if (stopped) break
                    onStart(m)
                    val packets = if (m.audio) download(m.talk) else emptyList()
                    if (stopped) break
                    if (packets.isNotEmpty()) {
                        Tone.GRANTED.play()
                        if (!play(packets)) break
                    }
                    onDone(m)
                }
            } catch (e: Exception) {
                Log.w(TAG, "rejeu impossible", e) // réseau coupé : le message reste proposé
            }
            onFinished(stopped)
        }, "rejeu").start()
    }

    fun stop() {
        stopped = true
    }

    /** Paquets Opus d'un message, vide s'il n'est pas enregistré. */
    private fun download(talk: Long): List<ByteArray> {
        val url = config.url.replaceFirst("wss://", "https://").substringBefore("/v1/") + "/v1/talk?talk=$talk"
        val request = Request.Builder().url(url)
            .header("X-Device", config.device).header("Authorization", "Bearer ${config.token}").build()
        client.newCall(request).execute().use { response ->
            if (response.code == 404) return emptyList()
            check(response.isSuccessful) { "réponse ${response.code}" }
            return parsePackets(response.body!!.bytes())
        }
    }

    /** Joue jusqu'au bout ; faux si la lecture a été coupée. */
    private fun play(packets: List<ByteArray>): Boolean {
        val track = newTrack()
        val pcm = ShortArray(PLAY_RATE * PACKET_MS / 1000) // les radios envoient des paquets de 60 ms
        try {
            OpusDecoder(PLAY_RATE).use { decoder ->
                track.play()
                for (packet in packets) {
                    if (stopped) return false
                    var n = decoder.decode(packet, pcm)
                    if (n <= 0) n = decoder.decode(null, pcm) // trame perdue à l'enregistrement : Opus comble
                    if (n > 0) track.write(pcm, 0, n) // bloque au rythme de la lecture
                }
                track.stop()
                Thread.sleep(200) // laisse le tampon se vider
            }
            return true
        } finally {
            track.release()
        }
    }

    companion object {
        /** Réponse de /v1/talk : pour chaque paquet, sa longueur sur 2 octets puis le paquet. */
        fun parsePackets(body: ByteArray): List<ByteArray> {
            val buffer = ByteBuffer.wrap(body)
            val out = ArrayList<ByteArray>()
            while (buffer.remaining() >= 2) {
                val n = buffer.short.toInt() and 0xffff
                if (n > buffer.remaining()) break
                out += ByteArray(n).also { buffer.get(it) }
            }
            return out
        }
    }
}
