package com.tenezis.pocpro

import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.util.Base64
import android.util.Log
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString
import okio.ByteString.Companion.toByteString
import org.json.JSONException
import org.json.JSONObject
import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.URI
import java.security.KeyStore
import java.security.cert.CertificateFactory
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLException
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager
import kotlin.concurrent.thread

/**
 * Une connexion au serveur : WebSocket pour le contrôle, UDP chiffré pour la voix.
 * Ne se reconnecte pas : le service crée un nouveau lien après [Listener.onClosed].
 */
class ServerLink(
    private val config: Config,
    private val listener: Listener,
    private val version: Int,
    private val versionName: String,
) {
    interface Listener {
        /** Message de contrôle, sur le thread principal. */
        fun onMessage(link: ServerLink, message: JSONObject)

        /** Fin de la connexion, une seule fois, sur le thread principal. */
        fun onClosed(link: ServerLink, reason: CloseReason)

        /** Voix reçue, sur un thread du réseau. */
        fun onVoice(frame: Frame)

        /** Données reçues, sur un thread du réseau : la radio doit rester éveillée le temps de les traiter. */
        fun onTraffic()
    }

    enum class CloseReason { NETWORK, CERTIFICATE, REFUSED, REPLACED }

    private val main = Handler(Looper.getMainLooper())
    private val client = client(config)
    private var socket: WebSocket? = null
    private var reason = CloseReason.NETWORK

    @Volatile private var udp: UdpVoice? = null
    @Volatile private var closed = false

    /** Dernière réception du serveur, en [SystemClock.elapsedRealtime]. */
    @Volatile var heardAt = SystemClock.elapsedRealtime()
        private set

    /**
     * Vrai pendant une conversation : l'UDP est entretenu pour que la voix passe sans détour. Le reste du
     * temps, rien ne part entre deux [keepalive] et la 4G peut se mettre en veille ; la voix arrive
     * d'abord par la WebSocket, le temps qu'un hello rouvre l'UDP.
     */
    @Volatile var warm = false
        set(value) {
            if (field == value) return
            field = value
            udp?.wake()
        }

    fun open() {
        socket = client.newWebSocket(Request.Builder().url(config.url).build(), Events())
    }

    /** Ferme sans prévenir [listener]. */
    fun close() {
        closed = true
        udp?.close()
        socket?.cancel()
    }

    /** Signe de vie, auquel le serveur répond. */
    fun keepalive() = send("keepalive")

    /** Le serveur ne répond plus : ferme et prévient [listener]. */
    fun fail() = finish(CloseReason.NETWORK)

    private fun heard() {
        heardAt = SystemClock.elapsedRealtime()
        listener.onTraffic()
    }

    fun send(type: String, group: Int? = null) {
        socket?.send(JSONObject().put("type", type).apply { if (group != null) put("group", group) }.toString())
    }

    /**
     * Demande ce qui a été dit dans le groupe après le message [talk], entendu en entier, ou à défaut pendant
     * les [offline] dernières secondes passées sans réseau.
     */
    fun sendMissed(group: Int, talk: Long, offline: Long) {
        val m = JSONObject().put("type", "missed").put("group", group)
        if (talk != 0L) m.put("talk", talk)
        if (offline > 0) m.put("offline", offline)
        socket?.send(m.toString())
    }

    fun sendCall(contact: Long) {
        socket?.send(JSONObject().put("type", "call").put("session", contact).toString())
    }

    fun sendSos(key: String, reason: String) {
        val sos = JSONObject().put("type", "sos").put("key", key)
        if (reason.isNotEmpty()) sos.put("reason", reason)
        socket?.send(sos.toString())
    }

    fun sendText(text: JSONObject, key: String) {
        socket?.send(JSONObject().put("type", "text").put("key", key).put("text", text).toString())
    }

    /** [type] : text_received ou text_read. */
    fun sendTextStatus(type: String, id: Long) {
        socket?.send(JSONObject().put("type", type).put("text", JSONObject().put("id", id)).toString())
    }

    fun sendPosition(position: JSONObject) {
        socket?.send(JSONObject().put("type", "position").put("position", position).toString())
    }

    fun sendScan(scan: JSONObject) {
        socket?.send(JSONObject().put("type", "scan").put("scan", scan).toString())
    }

    fun sendDuty(off: Boolean) {
        socket?.send(JSONObject().put("type", "duty").put("off", off).toString())
    }

    fun sendBattery(battery: Battery) {
        val json = JSONObject().put("level", battery.level).put("charging", battery.charging)
        socket?.send(JSONObject().put("type", "battery").put("battery", json).toString())
    }

    /** [state] : download, install, confirm ou failed. */
    fun sendUpdateStatus(state: String, reason: String?) {
        val status = JSONObject().put("state", state).apply { if (reason != null) put("reason", reason.take(280)) }
        socket?.send(JSONObject().put("type", "update_status").put("update_status", status).toString())
    }

    fun sendVoice(frame: Frame) {
        if (udp?.send(frame) != true) socket?.send(frame.encode().toByteString())
    }

    /** Envoie un paquet sans contenu, pour que le réseau mobile soit prêt quand la voix part. */
    fun keepAwake() { udp?.hello() }

    private fun finish(reason: CloseReason) {
        main.post {
            if (closed) return@post
            close()
            listener.onClosed(this, reason)
        }
    }

    private inner class Events : WebSocketListener() {
        override fun onOpen(webSocket: WebSocket, response: Response) {
            val auth = JSONObject().put("type", "auth").put("device", config.device).put("token", config.token)
                .put("version", version).put("version_name", versionName)
            webSocket.send(auth.toString())
        }

        override fun onMessage(webSocket: WebSocket, text: String) {
            heard()
            val message = try {
                JSONObject(text)
            } catch (e: JSONException) {
                Log.w(TAG, "message illisible")
                return
            }
            when (message.optString("type")) {
                "welcome" -> {
                    val cipher = VoiceCipher(
                        Base64.decode(message.getString("voice_key"), Base64.DEFAULT),
                        message.getLong("session").toInt(),
                    )
                    message.remove("voice_key")
                    if (!closed) udp = UdpVoice(URI(config.url).host, message.getInt("udp_port"), cipher)
                }
                "error" -> when (message.optString("code")) {
                    "auth" -> reason = CloseReason.REFUSED
                    "replaced" -> reason = CloseReason.REPLACED
                }
            }
            main.post { if (!closed) listener.onMessage(this@ServerLink, message) }
        }

        override fun onMessage(webSocket: WebSocket, bytes: ByteString) {
            heard()
            Frame.decode(bytes.toByteArray())?.let { if (it.kind == Frame.VOICE) listener.onVoice(it) }
        }

        override fun onClosing(webSocket: WebSocket, code: Int, reason: String) = finish(this@ServerLink.reason)

        override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
            if (!closed) Log.w(TAG, "connexion perdue : $t")
            finish(if (t is SSLException && udp == null) CloseReason.CERTIFICATE else reason)
        }
    }

    /** Voix en UDP. Tant que le serveur n'a pas répondu récemment, la voix passe par la WebSocket. */
    private inner class UdpVoice(host: String, port: Int, private val cipher: VoiceCipher) {
        private val socket = DatagramSocket()
        private val hello = Frame(Frame.HELLO, 0, 0, 0, ByteArray(0))
        @Volatile private var server: InetSocketAddress? = null
        @Volatile private var confirmedAt = -FRESH_MS
        private val signal = LinkedBlockingQueue<Unit>()

        init {
            thread(name = "udp-hello") {
                while (!closed) {
                    if (warm) {
                        try {
                            if (server == null) server = InetSocketAddress(InetAddress.getByName(host), port)
                            transmit(hello)
                        } catch (e: IOException) {
                            if (!closed) Log.w(TAG, "hello UDP : ${e.message}")
                        }
                    }
                    val pause = when {
                        !warm -> Long.MAX_VALUE // jusqu'au prochain [wake]
                        fresh() -> HELLO_MS
                        else -> RETRY_MS
                    }
                    signal.poll(pause, TimeUnit.MILLISECONDS)
                }
            }
            thread(name = "udp-reception") {
                val packet = DatagramPacket(ByteArray(VoiceCipher.MAX_PACKET), VoiceCipher.MAX_PACKET)
                while (!closed) {
                    try {
                        packet.length = VoiceCipher.MAX_PACKET
                        socket.receive(packet)
                    } catch (e: IOException) {
                        if (!closed) Thread.sleep(100)
                        continue
                    }
                    val frame = cipher.open(packet.data.copyOf(packet.length)) ?: continue
                    heard()
                    if (frame.kind == Frame.HELLO) {
                        if (!fresh()) Log.i(TAG, "voix en UDP")
                        confirmedAt = SystemClock.elapsedRealtime()
                    } else listener.onVoice(frame)
                }
            }
        }

        private fun fresh() = SystemClock.elapsedRealtime() - confirmedAt < FRESH_MS

        fun send(frame: Frame): Boolean {
            if (!fresh()) return false
            return try {
                transmit(frame)
                true
            } catch (e: IOException) {
                false
            }
        }

        fun hello() {
            try {
                transmit(hello)
            } catch (e: IOException) {
                // sans gravité : la voix suivra de toute façon
            }
        }

        private fun transmit(frame: Frame) {
            val data = cipher.seal(frame)
            socket.send(DatagramPacket(data, data.size, server ?: return))
        }

        /** [warm] a changé : un hello part tout de suite. */
        fun wake() { signal.offer(Unit) }

        fun close() {
            socket.close()
            wake()
        }
    }

    companion object {
        const val FRESH_MS = 40_000L
        const val HELLO_MS = 8000L // pendant une conversation : garde la 4G prête
        const val RETRY_MS = 500L

        fun client(config: Config): OkHttpClient {
            val builder = OkHttpClient.Builder()
                .connectTimeout(10, TimeUnit.SECONDS) // connexion morte : voir le keepalive de PttService
            if (config.ca != null) {
                val certificate = CertificateFactory.getInstance("X.509").generateCertificate(config.ca.byteInputStream())
                val store = KeyStore.getInstance(KeyStore.getDefaultType()).apply {
                    load(null)
                    setCertificateEntry("serveur", certificate)
                }
                val trust = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
                    .apply { init(store) }.trustManagers.first { it is X509TrustManager } as X509TrustManager
                val tls = SSLContext.getInstance("TLS").apply { init(null, arrayOf(trust), null) }
                builder.sslSocketFactory(tls.socketFactory, trust)
            }
            return builder.build()
        }
    }
}
