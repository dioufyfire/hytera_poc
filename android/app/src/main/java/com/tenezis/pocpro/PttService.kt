package com.tenezis.pocpro

import android.annotation.SuppressLint
import android.app.Notification
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.ConnectivityManager
import android.net.Network
import android.net.wifi.WifiManager
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.util.Log
import android.view.KeyEvent
import org.json.JSONObject

/**
 * Cœur de l'app : garde la connexion, réagit au PTT et joue la voix, écran éteint compris.
 * Tout se passe sur le thread principal, sauf la réception de la voix.
 */
class PttService : Service(), ServerLink.Listener {
    private val main = Handler(Looper.getMainLooper())
    private val player = Player()
    private var config: Config? = null
    private var link: ServerLink? = null
    private var talker: Talker? = null
    private var attempts = 0
    private var network: Network? = null

    private lateinit var wakeLock: PowerManager.WakeLock
    private lateinit var wifiLock: WifiManager.WifiLock

    private var state
        get() = PttState.current
        set(value) { PttState.current = value }

    private val preferences by lazy { getSharedPreferences("ptt", MODE_PRIVATE) }

    private val keys = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            if (intent.action == HardwareKeys.ACTION_PTT_RELEASE) return pttUp()
            if (intent.getIntExtra("keycode", -1) != HardwareKeys.PTT) return
            if (intent.getIntExtra("action", -1) == KeyEvent.ACTION_DOWN) pttDown() else pttUp()
        }
    }

    private val networks = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(available: Network) {
            main.post {
                if (network == available) return@post
                Log.i(TAG, "reseau disponible")
                network = available
                reconnect(0) // l'ancienne connexion passait par l'autre réseau
            }
        }

        override fun onLost(lost: Network) {
            main.post { if (network == lost) network = null }
        }
    }

    @SuppressLint("WakelockTimeout") // la radio doit rester joignable en permanence
    override fun onCreate() {
        super.onCreate()
        startForeground(1, notification())
        wakeLock = getSystemService(PowerManager::class.java).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "pocpro:ptt")
        wakeLock.acquire()
        @Suppress("DEPRECATION") // le remplaçant demande Android 10
        wifiLock = (applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager)
            .createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "pocpro")
        wifiLock.acquire()

        val filter = IntentFilter(HardwareKeys.ACTION_KEY)
        filter.addAction(HardwareKeys.ACTION_PTT_RELEASE)
        registerReceiver(keys, filter, HardwareKeys.SENDER_PERMISSION, null)
        getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(networks)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (config == null || intent?.action == ACTION_RELOAD) {
            config = Config.load(this)
            attempts = 0
            reconnect(0)
        }
        if (intent?.action == ACTION_JOIN) join(intent.getIntExtra(EXTRA_GROUP, 0))
        return START_STICKY
    }

    override fun onDestroy() {
        getSystemService(ConnectivityManager::class.java).unregisterNetworkCallback(networks)
        unregisterReceiver(keys)
        main.removeCallbacksAndMessages(null)
        talker?.stop()
        link?.close()
        player.close()
        wifiLock.release()
        wakeLock.release()
        state = PttState()
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    // --- Connexion ---

    private fun reconnect(delayMs: Long) {
        link?.close()
        link = null
        stopTalking()
        main.removeCallbacks(connect)
        if (config == null) {
            state = PttState(Connection.NOT_CONFIGURED)
            return
        }
        main.postDelayed(connect, delayMs)
    }

    private val connect = Runnable {
        val config = config ?: return@Runnable
        link = ServerLink(config, this).also { it.open() }
        if (state.connection == Connection.CONNECTED || state.connection == Connection.NOT_CONFIGURED) {
            state = state.copy(connection = Connection.CONNECTING, speaker = null, online = 0)
        }
    }

    override fun onClosed(link: ServerLink, reason: ServerLink.CloseReason) {
        if (link != this.link) return
        val connection = when (reason) {
            ServerLink.CloseReason.NETWORK -> Connection.CONNECTING
            ServerLink.CloseReason.CERTIFICATE -> Connection.BAD_CERTIFICATE
            ServerLink.CloseReason.REFUSED -> Connection.REFUSED
            ServerLink.CloseReason.REPLACED -> Connection.REPLACED
        }
        if (state.connection == Connection.CONNECTED) playTone(Tone.LOST)
        state = state.copy(connection = connection, speaker = null, online = 0)
        val slow = reason == ServerLink.CloseReason.REFUSED || reason == ServerLink.CloseReason.REPLACED
        val delay = if (slow) RETRY_MS.last() else RETRY_MS[attempts.coerceAtMost(RETRY_MS.lastIndex)]
        attempts++
        Log.i(TAG, "deconnecte ($reason), nouvel essai dans $delay ms")
        reconnect(delay)
    }

    override fun onMessage(link: ServerLink, message: JSONObject) {
        if (link != this.link) return
        val group = message.optInt("group")
        val speaker = message.optJSONObject("speaker")?.optString("label")
        when (message.optString("type")) {
            "welcome" -> {
                attempts = 0
                val list = message.optJSONArray("groups")
                val groups = (0 until (list?.length() ?: 0)).map {
                    list!!.getJSONObject(it).run { Group(getInt("id"), getString("name")) }
                }
                state = state.copy(connection = Connection.CONNECTED, groups = groups, group = 0)
                Log.i(TAG, "connecte, ${groups.size} groupe(s)")
                val wanted = preferences.getInt(EXTRA_GROUP, 0)
                (groups.firstOrNull { it.id == wanted } ?: groups.firstOrNull())?.let { link.send("join", it.id) }
            }
            "joined" -> {
                state = state.copy(group = group, speaker = speaker)
                preferences.edit().putInt(EXTRA_GROUP, group).apply()
            }
            "presence" -> if (group == state.group) {
                state = state.copy(online = message.optJSONArray("online")?.length() ?: 0)
            }
            "floor_granted" -> if (group == state.group) {
                val t = talker
                if (t != null) t.grant() else link.send("floor_release") // relâché avant l'accord
            }
            "floor_denied" -> refuse(Talk.DENIED)
            "floor_revoked" -> refuse(Talk.CUT)
            "floor_taken" -> {
                player.speakerChanged()
                state = state.copy(speaker = speaker)
            }
            "floor_idle" -> {
                player.speakerDone()
                state = state.copy(speaker = null)
            }
            "error" -> Log.w(TAG, "erreur du serveur : ${message.optString("code")}")
        }
    }

    override fun onVoice(frame: Frame) = player.add(frame)

    private fun join(group: Int) {
        if (state.connection == Connection.CONNECTED && group != state.group) {
            stopTalking()
            link?.send("join", group)
        }
    }

    // --- Prise de parole ---

    private fun pttDown() {
        if (talker != null) return // répétition de la touche
        val link = link
        if (link == null || state.connection != Connection.CONNECTED || state.group == 0) {
            playTone(Tone.DENIED)
            return
        }
        state = state.copy(talk = Talk.WAITING)
        lateinit var t: Talker
        t = Talker(state.group, link::sendVoice) { result ->
            main.post {
                if (talker == t && result == Talker.Result.MIC_ERROR) {
                    stopTalking()
                    showBriefly(Talk.MIC_ERROR)
                    playTone(Tone.DENIED)
                }
            }
        }
        talker = t
        link.send("floor_request")
        t.start { main.post { if (talker == t) state = state.copy(talk = Talk.TALKING) } }
    }

    private fun pttUp() {
        if (talker != null) stopTalking()
    }

    private fun stopTalking() {
        val t = talker ?: return
        t.stop()
        talker = null
        link?.send("floor_release")
        state = state.copy(talk = Talk.NONE)
    }

    private fun refuse(why: Talk) {
        val t = talker ?: return
        t.stop()
        talker = null
        showBriefly(why)
        playTone(Tone.DENIED)
    }

    private fun showBriefly(talk: Talk) {
        state = state.copy(talk = talk)
        main.postDelayed({ if (state.talk == talk) state = state.copy(talk = Talk.NONE) }, 2000)
    }

    private fun playTone(tone: Tone) {
        Thread({ tone.play() }, "bip").start()
    }

    @Suppress("DEPRECATION") // les canaux de notification n'existent qu'à partir d'Android 8
    private fun notification(): Notification {
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE,
        )
        return Notification.Builder(this)
            .setSmallIcon(R.drawable.ic_launcher)
            .setContentTitle(getString(R.string.app_name))
            .setContentIntent(open)
            .setOngoing(true)
            .build()
    }

    companion object {
        private val RETRY_MS = longArrayOf(1000, 2000, 5000, 10_000, 30_000)
        private const val ACTION_RELOAD = "com.tenezis.pocpro.RELOAD"
        private const val ACTION_JOIN = "com.tenezis.pocpro.JOIN"
        private const val EXTRA_GROUP = "group"

        fun start(context: Context) {
            context.startService(Intent(context, PttService::class.java))
        }

        /** Relit la configuration et se reconnecte. */
        fun reload(context: Context) {
            context.startService(Intent(context, PttService::class.java).setAction(ACTION_RELOAD))
        }

        fun join(context: Context, group: Int) {
            context.startService(
                Intent(context, PttService::class.java).setAction(ACTION_JOIN).putExtra(EXTRA_GROUP, group),
            )
        }
    }
}
