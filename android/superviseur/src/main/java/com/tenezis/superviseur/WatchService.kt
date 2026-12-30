package com.tenezis.superviseur

import android.annotation.SuppressLint
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.net.wifi.WifiManager
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import android.webkit.CookieManager
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import java.security.cert.X509Certificate
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLContext
import javax.net.ssl.X509TrustManager

/**
 * Veille du superviseur : garde ouvert le flux d'événements de la console (/api/events), même écran
 * éteint, et prévient d'un SOS par une notification plein écran qui sonne comme un réveil.
 * Elle utilise la connexion de la console : il suffit de se connecter une fois dans l'app.
 * Si l'utilisateur l'a choisi, elle garde aussi le téléphone éveillé pendant qu'un groupe est écouté
 * hors de l'écran (voir MainActivity) : la voix elle-même reste dans la console.
 */
class WatchService : Service() {
    @Volatile private var running = false
    @Volatile private var connected = false
    private var worker: Thread? = null
    private val ringing = mutableSetOf<Int>() // SOS notifiés et pas encore pris en charge
    private var alertsShown = 0
    private var shown = "" // texte de la notification de veille
    private var cpu: PowerManager.WakeLock? = null
    private var wifi: WifiManager.WifiLock? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(QUIET, "Veille", NotificationManager.IMPORTANCE_MIN))
        nm.createNotificationChannel(NotificationChannel(SOS, "Alarmes SOS", NotificationManager.IMPORTANCE_HIGH).apply {
            setSound(RingtoneManager.getDefaultUri(RingtoneManager.TYPE_ALARM),
                AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_ALARM).setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION).build())
            enableVibration(true)
            setBypassDnd(true)
        })
        nm.createNotificationChannel(NotificationChannel(ALERTS, "Alertes automatiques", NotificationManager.IMPORTANCE_DEFAULT))
        status("Veille des SOS en cours de connexion")
        current = this
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == LISTEN) listen(intent.getBooleanExtra(ON, false))
        if (!running) {
            running = true
            worker = Thread(::loop, "veille").apply { isDaemon = true; start() }
        } else if (intent?.action == CHECK) {
            if (connected) Thread { runCatching { check() } }.start()
            else worker?.interrupt() // en attente de connexion : réessaie tout de suite (l'utilisateur vient de se connecter)
        }
        return START_STICKY
    }

    override fun onDestroy() {
        running = false
        worker?.interrupt()
        listen(false)
        current = null
        super.onDestroy()
    }

    /** Reste connecté au flux ; chaque ligne « data: » demande l'état des alarmes. */
    private fun loop() {
        while (running) {
            val server = Server.get(this)
            val cookie = server?.let(::cookie)
            Log.i(TAG, "veille : serveur ${server != null}, cookie ${cookie != null}")
            if (server == null || cookie == null) { status("Connectez-vous dans l'app pour activer la veille des SOS"); pause(15); continue }
            try {
                val request = Request.Builder().url("$server/api/events").header("Cookie", cookie).build()
                client.newCall(request).execute().use { response ->
                    if (response.code == 401) { status("Connectez-vous dans l'app pour activer la veille des SOS"); pause(15); return@use }
                    if (!response.isSuccessful) throw IllegalStateException("réponse ${response.code}")
                    status("Veille des SOS active")
                    connected = true
                    Log.i(TAG, "veille connectée")
                    val source = response.body!!.source()
                    while (running) {
                        val line = source.readUtf8Line() ?: break
                        if (line.startsWith("data:")) check()
                    }
                    connected = false
                }
            } catch (e: Exception) {
                connected = false
                if (!running) return
                Log.w(TAG, "flux interrompu : ${e.message}")
                status("Veille des SOS : serveur injoignable, nouvel essai dans 10 s")
                pause(10)
            }
        }
    }

    /** Lit l'état de la console et met les notifications à jour. */
    @Synchronized private fun check() {
        val server = Server.get(this) ?: return
        val cookie = cookie(server) ?: return
        val body = client.newCall(Request.Builder().url("$server/api/state").header("Cookie", cookie).build()).execute().use {
            if (!it.isSuccessful) return
            it.body!!.string()
        }
        val state = JSONObject(body)
        val nm = getSystemService(NotificationManager::class.java)
        val active = mutableMapOf<Int, JSONObject>()
        state.optJSONArray("alarms")?.let { list ->
            for (i in 0 until list.length()) list.getJSONObject(i).takeIf { !it.has("acked_at") }?.let { active[it.getInt("id")] = it }
        }
        for (id in ringing.toList()) if (id !in active) { nm.cancel(SOS_BASE + id); ringing.remove(id) }
        if (!MainActivity.visible) { // à l'écran, la console sonne elle-même
            for ((id, alarm) in active) if (ringing.add(id)) sos(nm, id, alarm)
        }
        val unseen = state.optJSONArray("alerts")?.let { list -> (0 until list.length()).count { !list.getJSONObject(it).has("seen_by") } } ?: 0
        if (unseen == 0) nm.cancel(ALERTS_ID)
        else if (unseen > alertsShown && !MainActivity.visible) {
            nm.notify(ALERTS_ID, Notification.Builder(this, ALERTS)
                .setSmallIcon(R.drawable.ic_notification)
                .setContentTitle(if (unseen > 1) "$unseen alertes en cours" else "1 alerte en cours")
                .setContentText("Batterie, zone, vitesse ou radio hors ligne : ouvrez la console.")
                .setContentIntent(openApp())
                .setAutoCancel(true)
                .build())
        }
        alertsShown = unseen
    }

    @SuppressLint("FullScreenIntentPolicy")
    private fun sos(nm: NotificationManager, id: Int, alarm: JSONObject) {
        val radio = alarm.optString("label").ifEmpty { alarm.optString("device") }
        val holder = alarm.optString("holder") // employé ou lieu à qui la radio est affectée
        val who = if (holder.isEmpty()) radio else "$holder ($radio)"
        val why = if (alarm.optString("reason") == "lone_worker") "Travailleur isolé sans réponse" else "Appel de détresse"
        val n = Notification.Builder(this, SOS)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle("SOS : $who")
            .setContentText("$why. Ouvrez la console pour le prendre en charge.")
            .setCategory(Notification.CATEGORY_ALARM)
            .setContentIntent(openApp())
            .setFullScreenIntent(openApp(), true)
            .setOngoing(true)
            .build()
        n.flags = n.flags or Notification.FLAG_INSISTENT // sonne jusqu'à ce qu'on ouvre la notification
        nm.notify(SOS_BASE + id, n)
    }

    private fun openApp() = PendingIntent.getActivity(this, 0,
        Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP),
        PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)

    /**
     * Écoute en arrière-plan : le processeur et le Wi-Fi restent éveillés, sinon le son se coupe
     * écran éteint. C'est ce qui use la batterie : seulement tant qu'une voix est ouverte hors de l'écran.
     */
    @Synchronized @Suppress("DEPRECATION") // HIGH_PERF sans effet depuis Android 14 : la 4G et le processeur suffisent
    private fun listen(on: Boolean) {
        if (on == (cpu != null)) return
        if (on) {
            cpu = getSystemService(PowerManager::class.java).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "pocpro:ecoute").apply {
                setReferenceCounted(false) // libérer après l'échéance ne plante pas
                acquire(MAX_LISTEN_MS) // filet de sécurité si l'app ne dit jamais que l'écoute est finie
            }
            wifi = applicationContext.getSystemService(WifiManager::class.java).createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "pocpro:ecoute").apply { acquire() }
        } else {
            cpu?.release(); cpu = null
            wifi?.release(); wifi = null
        }
        Log.i(TAG, "écoute en arrière-plan : $on")
        status(shown)
    }

    @Synchronized private fun status(text: String) {
        shown = text
        val n = Notification.Builder(this, QUIET)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(text)
            .setContentText(if (cpu != null) "Écoute du groupe en arrière-plan : batterie sollicitée" else null)
            .setContentIntent(openApp())
            .setOngoing(true)
            .build()
        if (Build.VERSION.SDK_INT >= 34) startForeground(STATUS_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        else startForeground(STATUS_ID, n)
    }

    /** Cookie de connexion de la console : il est posé pour les adresses /api/ seulement. */
    private fun cookie(server: String): String? = CookieManager.getInstance().getCookie("$server/api/")

    private fun pause(seconds: Long) = runCatching { Thread.sleep(seconds * 1000) }

    private val client by lazy {
        val b = OkHttpClient.Builder().readTimeout(60, TimeUnit.SECONDS) // le serveur écrit au moins toutes les 20 s
        if (Server.get(this)?.let(Server::local) == true) { // serveur d'essai local : certificat de développement
            val all = object : X509TrustManager {
                override fun checkClientTrusted(c: Array<X509Certificate>, a: String) {}
                override fun checkServerTrusted(c: Array<X509Certificate>, a: String) {}
                override fun getAcceptedIssuers() = arrayOf<X509Certificate>()
            }
            val ssl = SSLContext.getInstance("TLS").apply { init(null, arrayOf(all), null) }
            b.sslSocketFactory(ssl.socketFactory, all).hostnameVerifier { _, _ -> true }
        }
        b.build()
    }

    companion object {
        private const val TAG = "Superviseur"
        private const val QUIET = "veille"
        private const val SOS = "sos"
        private const val ALERTS = "alertes"
        private const val STATUS_ID = 1
        private const val ALERTS_ID = 2
        private const val SOS_BASE = 1000
        const val CHECK = "check"
        private const val LISTEN = "listen"
        private const val ON = "on"
        private const val MAX_LISTEN_MS = 12 * 60 * 60 * 1000L

        fun start(context: Context, action: String? = null) {
            context.startForegroundService(Intent(context, WatchService::class.java).setAction(action))
        }

        /** Garde le téléphone éveillé pour l'écoute hors de l'écran, ou le laisse dormir. */
        fun listen(context: Context, on: Boolean) {
            // Veille déjà lancée : on lui parle directement, car Android refuse de démarrer un service depuis l'arrière-plan
            current?.let { return it.listen(on) }
            if (on) runCatching { context.startForegroundService(Intent(context, WatchService::class.java).setAction(LISTEN).putExtra(ON, true)) }
        }

        @Volatile private var current: WatchService? = null
    }
}
