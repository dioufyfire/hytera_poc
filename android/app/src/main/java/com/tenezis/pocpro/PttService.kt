package com.tenezis.pocpro

import android.app.Notification
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.location.Location
import android.net.ConnectivityManager
import android.net.Network
import android.net.wifi.WifiManager
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.os.SystemClock
import android.util.Log
import android.view.KeyEvent
import org.json.JSONObject
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.UUID

/**
 * Cœur de l'app : garde la connexion, réagit au PTT et joue la voix, écran éteint compris.
 * Tout se passe sur le thread principal, sauf la réception de la voix.
 *
 * Batterie : au repos, la radio dort. Un paquet du serveur, une touche ou une alarme la réveille, et
 * un keepalive par minute garde la connexion. Elle reste éveillée, Wi-Fi et UDP prêts, pendant une
 * conversation et [HOT_MS] après, pour que les réponses partent et arrivent sans délai. Les délais du
 * [main] ne courent que radio éveillée : un délai qui doit sonner pendant le sommeil passe par [Wakeup].
 */
class PttService : Service(), ServerLink.Listener {
    private val main = Handler(Looper.getMainLooper())
    private val player = Player()
    private var config: Config? = null
    private var link: ServerLink? = null
    private var talker: Talker? = null
    private var attempts = 0
    private var network: Network? = null

    private lateinit var awake: Awake
    private lateinit var wifiLock: WifiManager.WifiLock
    private var canSleep = false // exemptée d'optimisation de batterie : ses réveils ne sont pas retardés
    private var keepaliveMs = 0L // annoncé par le serveur, 0 : serveur ancien, la radio ne dort pas
    private var hotUntil = 0L // fin de la conversation en cours, en elapsedRealtime
    private var keepaliveAt = 0L
    private var positionDue = false // à envoyer avec le prochain keepalive
    private var batteryDue = false
    private val tick by lazy { Wakeup(this, "keepalive", ::keepalive) }
    private val loneWorkerAlarm by lazy { Wakeup(this, "isole") { loneWorker.due() } }

    private var state
        get() = PttState.current
        set(value) {
            val before = PttState.current.connection == Connection.CONNECTED
            PttState.current = value
            led.show(Led.lightFor(value))
            val after = value.connection == Connection.CONNECTED
            power()
            if (before == after) return
            main.removeCallbacks(remindOffline)
            if (!after) main.postDelayed(remindOffline, REMIND_MS)
        }

    private val preferences by lazy { getSharedPreferences("ptt", MODE_PRIVATE) }
    private val sos by lazy { Sos(preferences) }
    private var sosHeld = false
    private var locate = false // demandé par le serveur
    private var nearby = false // de même : sans GPS, envoyer les Wi-Fi et antennes captés
    private val locator by lazy { Locator(this, ::positionChanged, onFix = ::learnSurroundings, onNoFix = { scanSurroundings(null) }) }
    private val surroundings by lazy { Surroundings(this, main) }
    private var scanDue: Scan? = null // à envoyer avec le prochain keepalive
    private var learnedAt = 0L
    private val batteryWatch by lazy { BatteryWatch(this) { batteryDue = true } }
    private val led by lazy { Led(this) }
    private val readTexts = mutableSetOf<Long>() // lus ici, même si le serveur ne le sait pas encore
    private val outbox = linkedMapOf<String, JSONObject>() // messages sans réponse du serveur, par clé
    private val heardAlarms = mutableSetOf<Int>() // une reconnexion ne refait pas sonner une alerte
    private val missed = MissedTracker(SystemClock::elapsedRealtime)
    private var askMissed = false // à demander au serveur une fois le groupe rejoint, après une reconnexion
    private var offlineSince = 0L // début de la coupure en cours (elapsedRealtime), 0 : en ligne
    private var replay: MissedPlayer? = null
    private var resumeReplay = false // rejeu coupé par la voix en direct, à reprendre ensuite
    private val loneWorker: LoneWorker by lazy {
        LoneWorker(main, later = { loneWorkerAlarm.inMs(it) }, ask = {
            if (state.sos != SosState.NONE) {
                loneWorker.alive() // le SOS est déjà parti
            } else {
                Log.i(TAG, "travailleur isole : appui demande")
                state = state.copy(askAlive = true)
                showScreen()
                playTone(Tone.ASK_ALIVE)
            }
        }, remind = { playTone(Tone.ASK_ALIVE) }, alarm = {
            Log.i(TAG, "travailleur isole : pas de reponse")
            state = state.copy(askAlive = false)
            startSos(Sos.LONE_WORKER)
        })
    }

    private val keys = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            if (intent.action == HardwareKeys.ACTION_PTT_RELEASE) return pttUp()
            val down = intent.getIntExtra("action", -1) == KeyEvent.ACTION_DOWN
            when (intent.getIntExtra("keycode", -1)) {
                HardwareKeys.PTT -> if (down) pttDown() else pttUp()
                HardwareKeys.SOS -> if (down) sosDown() else sosUp()
            }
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
            main.post {
                if (network == lost) network = null
                if (offlineSince == 0L) offlineSince = SystemClock.elapsedRealtime()
            }
        }
    }

    override fun onCreate() {
        super.onCreate()
        startForeground(1, notification())
        if (sos.key != null) state = state.copy(sos = SosState.SENDING) // resté sans réponse avant l'arrêt
        state = state.copy(offDuty = preferences.getBoolean(OFF_DUTY, false))
        updateLoneWorker() // suivi même sans réseau
        missed.restore(preferences.getInt(MISSED_GROUP, 0), preferences.getLong(MISSED_HEARD, 0))
        val powerManager = getSystemService(PowerManager::class.java)
        awake = Awake(powerManager)
        canSleep = powerManager.isIgnoringBatteryOptimizations(packageName)
        if (!canSleep) Log.w(TAG, "app soumise a l'optimisation de batterie : la radio restera eveillee")
        @Suppress("DEPRECATION") // le remplaçant demande Android 10
        wifiLock = (applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager)
            .createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "pocpro")
        wifiLock.setReferenceCounted(false)
        power()

        val filter = IntentFilter(HardwareKeys.ACTION_KEY)
        filter.addAction(HardwareKeys.ACTION_PTT_RELEASE)
        registerReceiver(keys, filter, HardwareKeys.SENDER_PERMISSION, null)
        getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(networks)
        batteryWatch.start()
        main.postDelayed(remindOffline, REMIND_MS)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (config == null || intent?.action == ACTION_RELOAD) {
            config = Config.load(this)
            attempts = 0
            reconnect(0)
        }
        updateLocator()
        when (intent?.action) {
            ACTION_JOIN -> join(intent.getIntExtra(EXTRA_GROUP, 0))
            ACTION_CONTACTS -> link?.send("contacts")
            ACTION_CALL -> link?.sendCall(intent.getLongExtra(EXTRA_CONTACT, 0))
            ACTION_HANG_UP -> link?.send("call_end")
            ACTION_ALIVE -> alive()
            ACTION_REPLAY -> startReplay()
            ACTION_STOP_REPLAY -> stopReplay(resume = false)
            ACTION_DISMISS_MISSED -> {
                stopReplay(resume = false)
                missed.messages.forEach { missed.done(it.talk) }
                missedChanged(notify = false)
            }
            ACTION_READ -> textRead(intent.getLongExtra(EXTRA_TEXT_ID, 0))
            ACTION_DUTY -> setOffDuty(intent.getBooleanExtra(EXTRA_OFF, false))
            ACTION_TEXT -> {
                val text = JSONObject().put("text", intent.getStringExtra(EXTRA_TEXT))
                    .put("group", intent.getIntExtra(EXTRA_GROUP, 0)).put("reply", intent.getLongExtra(EXTRA_TEXT_ID, 0))
                outbox[UUID.randomUUID().toString()] = text
                sendOutbox.run()
            }
        }
        power()
        return START_STICKY
    }

    override fun onDestroy() {
        getSystemService(ConnectivityManager::class.java).unregisterNetworkCallback(networks)
        unregisterReceiver(keys)
        batteryWatch.stop()
        main.removeCallbacksAndMessages(null)
        talker?.stop()
        locator.close()
        surroundings.close()
        tick.close()
        loneWorkerAlarm.close()
        link?.close()
        player.close()
        wifiLock.release()
        awake.release()
        PttState.current = PttState()
        led.show(Led.Light.OFF)
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    // --- Connexion ---

    private fun reconnect(delayMs: Long) {
        if (offlineSince == 0L) offlineSince = SystemClock.elapsedRealtime()
        link?.close()
        link = null
        stopTalking()
        main.removeCallbacks(connect)
        if (config == null) {
            state = PttState(Connection.NOT_CONFIGURED, sos = state.sos)
            return
        }
        main.postDelayed(connect, delayMs)
    }

    private var updater: Updater? = null

    /** Peut venir du thread de téléchargement. */
    private fun reportUpdate(state: String, reason: String?) {
        main.post { link?.sendUpdateStatus(state, reason) }
    }

    private fun busy() = state.let {
        it.talk == Talk.TALKING || it.talk == Talk.WAITING || it.speaker != null || it.call != null || it.sos != SosState.NONE
    }

    private val connect = Runnable {
        val config = config ?: return@Runnable
        if (updater?.config != config) updater = Updater(this, ServerLink.client(config), config, ::reportUpdate, ::busy)
        link = ServerLink(config, this, Updater.installedVersion(this), Updater.installedName(this)).also { it.open() }
        if (state.connection == Connection.CONNECTED || state.connection == Connection.NOT_CONFIGURED) {
            state = state.copy(connection = Connection.CONNECTING, speaker = null, online = 0, call = null)
        }
    }

    override fun onClosed(link: ServerLink, reason: ServerLink.CloseReason) {
        if (link != this.link) return
        tick.inMs(0)
        main.removeCallbacks(checkKeepalive)
        val connection = when (reason) {
            ServerLink.CloseReason.NETWORK -> Connection.CONNECTING
            ServerLink.CloseReason.CERTIFICATE -> Connection.BAD_CERTIFICATE
            ServerLink.CloseReason.REFUSED -> Connection.REFUSED
            ServerLink.CloseReason.REPLACED -> Connection.REPLACED
        }
        if (state.connection == Connection.CONNECTED) playTone(Tone.LOST)
        state = state.copy(connection = connection, speaker = null, online = 0, call = null)
        val slow = reason == ServerLink.CloseReason.REFUSED || reason == ServerLink.CloseReason.REPLACED
        val delay = when {
            slow -> RETRY_MS.last()
            state.sos == SosState.SENDING -> RETRY_MS[attempts.coerceAtMost(1)] // urgent : pas d'attente longue
            else -> RETRY_MS[attempts.coerceAtMost(RETRY_MS.lastIndex)]
        }
        attempts++
        if (reason == ServerLink.CloseReason.REFUSED) {
            locate = false
            updateLocator()
        }
        Log.i(TAG, "deconnecte ($reason), nouvel essai dans $delay ms")
        reconnect(delay)
    }

    /** Rappelle chaque minute que la radio n'est pas joignable. */
    private val remindOffline = object : Runnable {
        override fun run() {
            main.postDelayed(this, REMIND_MS)
            if (config == null) return // pas encore préparée
            Log.i(TAG, "toujours deconnecte")
            playTone(Tone.LOST)
        }
    }

    override fun onMessage(link: ServerLink, message: JSONObject) {
        if (link != this.link) return
        handle(link, message)
        power()
    }

    private fun handle(link: ServerLink, message: JSONObject) {
        val group = message.optInt("group")
        val speaker = message.optJSONObject("speaker")?.optString("label")
        when (message.optString("type")) {
            "welcome" -> {
                attempts = 0
                askMissed = true
                val list = message.optJSONArray("groups")
                val groups = (0 until (list?.length() ?: 0)).map {
                    list!!.getJSONObject(it).run { Group(getInt("id"), getString("name")) }
                }
                keepaliveMs = message.optInt("keepalive") * 1000L
                heat() // confirme l'UDP tout de suite
                state = state.copy(connection = Connection.CONNECTED, name = message.optString("label"), groups = groups, group = 0, call = null, alarms = emptyList(), quickTexts = quickTexts(message))
                Log.i(TAG, "connecte, ${groups.size} groupe(s), keepalive ${keepaliveMs / 1000} s, veille ${if (sleepy()) "oui" else "non"}")
                tick.inMs(keepaliveMs.takeIf { it > 0 } ?: LEGACY_KEEPALIVE_MS)
                val wanted = preferences.getInt(EXTRA_GROUP, 0)
                (groups.firstOrNull { it.id == wanted } ?: groups.firstOrNull())?.let { link.send("join", it.id) }
                locate = message.optBoolean("locate")
                nearby = message.optBoolean("nearby")
                val minutes = message.optInt("lone_worker")
                preferences.edit().putInt(LONE_WORKER, minutes).apply()
                updateLoneWorker()
                if (state.offDuty) link.sendDuty(true) // le serveur l'a peut-être oublié en redémarrant
                updateLocator()
                sendPosition()
                sendBattery()
                // Même déjà reçu, notre SOS est renvoyé : il a pu être pris en charge pendant la coupure.
                sos.key?.let { link.sendSos(it, sos.reason) }
                sendOutbox.run()
                message.optJSONObject("update")?.let { updater?.offer(it) }
                main.removeCallbacks(resendSos)
                main.postDelayed(resendSos, Sos.RESEND_MS) // sans effet une fois reçu
            }
            "update" -> message.optJSONObject("update")?.let { updater?.offer(it) }
            "locate" -> { // heures de service, SOS en cours
                locate = message.optBoolean("locate")
                nearby = message.optBoolean("nearby")
                Log.i(TAG, "localisation ${if (locate) "demandee" else "coupee"} par le serveur")
                updateLocator()
                sendPosition()
            }
            "sos" -> alarm(message)?.let(::alarmRaised)
            "sos_received" -> if (sos.isOurs(message)) {
                if (state.sos != SosState.RECEIVED) playTone(Tone.SOS_RECEIVED)
                state = state.copy(sos = SosState.RECEIVED)
                Log.i(TAG, "SOS recu par le serveur")
            }
            "sos_cleared" -> {
                if (sos.isOurs(message)) {
                    sos.clear()
                    state = state.copy(sos = SosState.NONE)
                    updateLocator()
                    playTone(Tone.SOS_CLEARED)
                    Log.i(TAG, "SOS pris en charge")
                }
                val id = alarm(message)?.id
                if (state.alarms.any { it.id == id }) {
                    state = state.copy(alarms = state.alarms.filter { it.id != id })
                    playTone(Tone.SOS_CLEARED)
                }
            }
            "text" -> message.optJSONObject("text")?.let(::textReceived)
            "text_sent" -> if (outbox.remove(message.optString("key")) != null) showBriefly(Talk.TEXT_SENT)
            "text_failed" -> if (outbox.remove(message.optString("key")) != null) {
                showBriefly(Talk.TEXT_FAILED)
                playTone(Tone.DENIED)
            }
            "contacts" -> {
                val list = message.optJSONArray("contacts")
                val contacts = (0 until (list?.length() ?: 0)).map {
                    list!!.getJSONObject(it).run { Contact(getLong("session"), getString("label")) }
                }
                if (contacts.isEmpty()) showBriefly(Talk.NOBODY)
                PttState.onContacts?.invoke(contacts)
            }
            "call_started" -> {
                heat()
                stopTalking()
                player.speakerDone()
                state = state.copy(group = group, call = speaker, speaker = null)
                if (message.optBoolean("caller")) {
                    playTone(Tone.CALL)
                } else {
                    ring.run()
                    showScreen()
                }
                Log.i(TAG, "appel prive")
            }
            "call_ended" -> {
                main.removeCallbacks(ring)
                stopTalking()
                player.speakerDone()
                state = state.copy(group = 0, call = null, speaker = null) // « joined » suit
                showBriefly(Talk.CALL_ENDED)
                playTone(Tone.CALL_ENDED)
            }
            "call_failed" -> {
                showBriefly(if (message.optString("reason") == "busy") Talk.DENIED else Talk.UNREACHABLE)
                playTone(Tone.DENIED)
            }
            "joined" -> {
                state = state.copy(group = group, speaker = speaker)
                preferences.edit().putInt(EXTRA_GROUP, group).apply()
                missed.joined(group)
                if (askMissed) {
                    askMissed = false
                    val offline = if (offlineSince == 0L) 0 else (SystemClock.elapsedRealtime() - offlineSince) / 1000
                    offlineSince = 0
                    if (missed.lastHeard != 0L || offline > 0) link.sendMissed(group, missed.lastHeard, offline)
                    Log.i(TAG, "messages manques demandes : apres ${missed.lastHeard}, $offline s sans reseau")
                }
            }
            "missed" -> {
                val list = message.optJSONArray("missed")
                val now = SystemClock.elapsedRealtime()
                val found = (0 until (list?.length() ?: 0)).map {
                    list!!.getJSONObject(it).run {
                        MissedMessage(getLong("talk"), optString("label"), now - optLong("age") * 1000, optBoolean("audio"))
                    }
                }
                if (group == state.group && missed.fromServer(found)) missedChanged(notify = true)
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
                if (state.call == null) missed.taken(message.optLong("talk"), group, speaker ?: "")
                stopReplay(resume = true) // le direct passe avant
                heat()
                player.speakerChanged()
                state = state.copy(speaker = speaker, announce = message.optBoolean("all"))
            }
            "floor_idle" -> {
                heat() // une réponse est probable
                player.speakerDone()
                state = state.copy(speaker = null, announce = false)
                if (missed.idle(message.optLong("talk"), message.optInt("frames"))) missedChanged(notify = true)
                preferences.edit().putInt(MISSED_GROUP, state.group).putLong(MISSED_HEARD, missed.lastHeard).apply()
                if (resumeReplay) main.postDelayed(resume, RESUME_MS)
            }
            "error" -> Log.w(TAG, "erreur du serveur : ${message.optString("code")}")
        }
    }

    override fun onVoice(frame: Frame) {
        missed.frame(frame.group)
        player.add(frame)
    }

    // --- Messages manqués ---

    /** Met l'écran à jour ; [notify] : bip, écran allumé, comme pour un message écrit. */
    private fun missedChanged(notify: Boolean) {
        state = state.copy(missed = missed.messages.size)
        main.removeCallbacks(forgetOld)
        if (state.missed > 0) main.postDelayed(forgetOld, FORGET_MS)
        if (!notify || state.missed == 0) return
        Log.i(TAG, "${state.missed} message(s) manque(s)")
        playTone(Tone.MESSAGE)
        showScreen()
    }

    /** Les messages trop anciens ne sont plus proposés. */
    private val forgetOld = Runnable { missedChanged(notify = false) }

    private fun startReplay() {
        val config = config ?: return
        val list = missed.messages
        if (replay != null || list.isEmpty() || busy() || state.connection != Connection.CONNECTED) return
        resumeReplay = false
        lateinit var p: MissedPlayer
        p = MissedPlayer(
            ServerLink.client(config), config, list,
            onStart = { m -> main.post { if (replay == p) state = state.copy(replaying = m.label) } },
            onDone = { m -> main.post { missed.done(m.talk) } },
            onFinished = { stopped ->
                main.post {
                    if (replay == p) replay = null
                    state = state.copy(replaying = null)
                    missedChanged(notify = false)
                    Log.i(TAG, if (stopped) "rejeu coupe" else "rejeu fini")
                }
            },
        )
        replay = p
        Log.i(TAG, "rejeu de ${list.size} message(s)")
        p.start()
    }

    private fun stopReplay(resume: Boolean) {
        val p = replay ?: return
        p.stop()
        resumeReplay = resume
    }

    /** Reprend le rejeu une fois la voix en direct finie. */
    private val resume = object : Runnable {
        override fun run() {
            if (!resumeReplay || state.speaker != null) return
            if (replay != null) { // la lecture coupée finit de s'arrêter
                main.postDelayed(this, RESUME_MS)
                return
            }
            startReplay()
        }
    }

    override fun onTraffic() = awake.briefly(TRAFFIC_MS)

    // --- Batterie ---

    private fun sleepy() = canSleep && keepaliveMs > 0

    /** Une conversation commence ou continue. */
    private fun heat() {
        hotUntil = SystemClock.elapsedRealtime() + HOT_MS
        main.removeCallbacks(cool)
        main.postDelayed(cool, HOT_MS) // radio éveillée jusque-là
        power()
    }

    private val cool = Runnable { power() }

    /** Décide si la radio peut dormir, et prépare ou relâche le Wi-Fi et l'UDP. À rappeler à chaque changement. */
    private fun power() {
        if (!::awake.isInitialized) return // état modifié avant la fin de onCreate
        val hot = SystemClock.elapsedRealtime() < hotUntil || busy() || state.askAlive
        val waiting = config != null && state.connection != Connection.CONNECTED // nouvel essai prévu par main
        awake.keep(!sleepy() || hot || waiting || outbox.isNotEmpty())
        if (hot) wifiLock.acquire() else if (wifiLock.isHeld) wifiLock.release()
        link?.warm = hot
    }

    /** Toutes les [keepaliveMs] : signe de vie, et ce qui peut attendre (position, batterie) part avec lui. */
    private fun keepalive() {
        tick.inMs(keepaliveMs.takeIf { it > 0 } ?: LEGACY_KEEPALIVE_MS)
        val link = link ?: return
        if (state.connection != Connection.CONNECTED) return
        if (positionDue) sendPosition()
        sendScan()
        if (batteryDue) sendBattery()
        if (keepaliveMs == 0L) return // serveur ancien : il ne connaît pas keepalive, et ses pings gardent la connexion
        awake.briefly(KEEPALIVE_REPLY_MS + TRAFFIC_MS)
        keepaliveAt = SystemClock.elapsedRealtime()
        link.keepalive()
        main.removeCallbacks(checkKeepalive)
        main.postDelayed(checkKeepalive, KEEPALIVE_REPLY_MS)
    }

    /** Sans réponse au keepalive, la connexion est morte même si Android ne le sait pas encore. */
    private val checkKeepalive = Runnable {
        val link = link ?: return@Runnable
        if (link.heardAt < keepaliveAt) {
            Log.w(TAG, "pas de reponse au keepalive")
            link.fail()
        }
    }

    /** Sonne jusqu'à ce qu'on réponde avec le PTT, mais se tait pendant que le correspondant parle. */
    private val ring = object : Runnable {
        override fun run() {
            main.removeCallbacks(this)
            if (state.call == null) return
            if (state.speaker == null) {
                Log.i(TAG, "sonnerie")
                playTone(Tone.CALL)
            }
            main.postDelayed(this, RING_MS)
        }
    }

    private fun join(group: Int) {
        if (state.connection == Connection.CONNECTED && group != state.group) {
            stopTalking()
            link?.send("join", group)
        }
    }

    // --- SOS ---

    private fun sosDown() {
        if (sosHeld) return // répétition de la touche
        sosHeld = true
        main.postDelayed(raiseSos, Sos.HOLD_MS)
    }

    private fun sosUp() {
        sosHeld = false
        main.removeCallbacks(raiseSos)
    }

    private val raiseSos = Runnable { startSos("") }

    /** Une activité de la personne : répond au suivi du travailleur isolé. */
    private fun alive() {
        if (loneWorker.alive()) {
            Log.i(TAG, "travailleur isole : reponse")
            state = state.copy(askAlive = false)
            playTone(Tone.GRANTED)
        }
    }

    private fun startSos(reason: String) {
        if (config == null || !sos.raise(reason)) return
        Log.i(TAG, "SOS declenche $reason")
        state = state.copy(sos = SosState.SENDING)
        updateLocator()
        showScreen()
        if (state.connection == Connection.CONNECTING) {
            attempts = 0
            reconnect(0) // sans attendre le prochain essai prévu
        }
        heat()
        resendSos.run()
    }

    private val resendSos = object : Runnable {
        override fun run() {
            if (state.sos != SosState.SENDING) return
            if (state.connection == Connection.CONNECTED) sos.key?.let { link?.sendSos(it, sos.reason) }
            main.removeCallbacks(this)
            main.postDelayed(this, Sos.RESEND_MS)
        }
    }

    private fun alarm(message: JSONObject) =
        message.optJSONObject("alarm")?.run { Alarm(getInt("id"), getString("label")) }

    /** Une autre radio est en détresse. */
    private fun alarmRaised(alarm: Alarm) {
        state = state.copy(alarms = state.alarms.filter { it.id != alarm.id } + alarm)
        if (!heardAlarms.add(alarm.id)) return
        heat()
        Log.i(TAG, "SOS d'une autre radio")
        playTone(Tone.ALARM)
        showScreen()
    }

    @Suppress("DEPRECATION") // allume l'écran depuis un service, seul moyen sur Android 7
    private fun showScreen() {
        getSystemService(PowerManager::class.java)
            .newWakeLock(PowerManager.SCREEN_BRIGHT_WAKE_LOCK or PowerManager.ACQUIRE_CAUSES_WAKEUP, "pocpro:sos")
            .acquire(SCREEN_MS)
        startActivity(Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    // --- Messages écrits ---

    private fun quickTexts(welcome: JSONObject): List<String> {
        val list = welcome.optJSONArray("texts") ?: return emptyList()
        return (0 until list.length()).map(list::getString)
    }

    private fun textReceived(text: JSONObject) {
        val id = text.getLong("id")
        if (id in readTexts) { // lu pendant une coupure
            link?.sendTextStatus("text_read", id)
            return
        }
        link?.sendTextStatus("text_received", id)
        if (state.texts.any { it.id == id }) return // renvoyé après une reconnexion
        val age = text.optLong("age") * 1000
        // Arrivé en retard : l'heure d'envoi évite de suivre une vieille consigne.
        val sentAt = if (age < LATE_MS) "" else
            SimpleDateFormat("dd/MM HH:mm", Locale.FRANCE).format(Date(System.currentTimeMillis() - age)) + "\n"
        val received = TextMessage(id, text.getString("label"), text.optInt("group"), sentAt + text.getString("text"))
        heat() // une réponse est probable
        state = state.copy(texts = state.texts + received)
        Log.i(TAG, "message recu")
        playTone(Tone.MESSAGE)
        showScreen()
    }

    private fun textRead(id: Long) {
        readTexts.add(id)
        val read = state.texts.firstOrNull { it.id == id }
        val history = if (read == null) state.history else (state.history + read).takeLast(HISTORY)
        state = state.copy(texts = state.texts.filter { it.id != id }, history = history)
        link?.sendTextStatus("text_read", id)
    }

    /** Envoie, puis renvoie jusqu'à la réponse du serveur, qui ne garde qu'un message par clé. */
    private val sendOutbox = object : Runnable {
        override fun run() {
            main.removeCallbacks(this)
            if (outbox.isEmpty() || state.connection != Connection.CONNECTED) return // repris à la connexion
            for ((key, text) in outbox) link?.sendText(text, key)
            main.postDelayed(this, TEXT_RESEND_MS)
        }
    }

    // --- Position ---

    private fun updateLocator() = locator.every(
        when {
            !locate -> 0
            state.sos != SosState.NONE -> Locator.SOS_MS // même hors service : l'agent appelle à l'aide
            state.offDuty -> 0
            else -> Locator.NORMAL_MS
        },
    )

    // --- Hors service ---

    /**
     * Hors service, l'agent n'est plus suivi : GPS éteint, plus de position envoyée, plus de question du
     * travailleur isolé. La radio reste une radio (parole, messages, SOS). Gardé après un redémarrage.
     */
    private fun setOffDuty(off: Boolean) {
        if (off == state.offDuty) return
        preferences.edit().putBoolean(OFF_DUTY, off).apply()
        state = state.copy(offDuty = off, askAlive = state.askAlive && !off)
        Log.i(TAG, if (off) "hors service" else "en service")
        if (state.connection == Connection.CONNECTED) link?.sendDuty(off)
        updateLoneWorker()
        updateLocator()
        if (off) scanDue = null else sendPosition()
    }

    private fun updateLoneWorker() {
        loneWorker.intervalMs = if (state.offDuty) 0 else preferences.getInt(LONE_WORKER, 0) * 60_000L
    }

    /** En SOS, chaque position part tout de suite ; sinon avec le keepalive suivant, sans réveiller la 4G exprès. */
    private fun positionChanged() {
        if (state.sos != SosState.NONE) sendPosition() else positionDue = true
    }

    private fun sendPosition() {
        if (locate && state.connection == Connection.CONNECTED) {
            locator.position()?.let { link?.sendPosition(it) }
            positionDue = false
        }
    }

    /** Le GPS n'a rien trouvé, ou [position] vient de lui : relève ce que la radio capte. */
    private fun scanSurroundings(position: JSONObject?) {
        if (!locate || !nearby) return
        awake.briefly(Surroundings.WAIT_MS + TRAFFIC_MS)
        surroundings.scan(position) {
            scanDue = it
            if (state.sos != SosState.NONE) sendScan()
        }
    }

    /** De temps en temps, dit au serveur quels Wi-Fi entourent une position sûre : il les reconnaîtra sans GPS. */
    private fun learnSurroundings(location: Location) {
        val now = SystemClock.elapsedRealtime()
        if (location.accuracy > LEARN_M || learnedAt != 0L && now - learnedAt < LEARN_MS || !nearby) return
        learnedAt = now
        scanSurroundings(locator.position())
    }

    private fun sendScan() {
        val scan = scanDue ?: return
        if (state.connection != Connection.CONNECTED) return // gardé pour la reconnexion
        scanDue = null
        val now = SystemClock.elapsedRealtime()
        if (locate && nearby && now - scan.takenAt < SCAN_MAX_MS) link?.sendScan(scan.json(now))
    }

    private fun sendBattery() {
        if (state.connection == Connection.CONNECTED) {
            batteryWatch.battery?.let { link?.sendBattery(it) }
            batteryDue = false
        }
    }

    // --- Prise de parole ---

    private fun pttDown() {
        if (talker != null) return // répétition de la touche
        if (state.askAlive) return alive() // c'est la réponse, pas une prise de parole
        loneWorker.alive()
        stopReplay(resume = false)
        val link = link
        if (link == null || state.connection != Connection.CONNECTED || state.group == 0) {
            playTone(Tone.DENIED)
            return
        }
        main.removeCallbacks(ring)
        heat()
        state = state.copy(talk = Talk.WAITING)
        lateinit var t: Talker
        t = Talker(state.group, link::sendVoice, link::keepAwake) { result ->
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
        heat() // une réponse est probable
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
        if (talker != null) return // ne cache pas « Parlez »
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
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(getString(R.string.app_name))
            .setContentIntent(open)
            .setOngoing(true)
            .build()
    }

    companion object {
        private val RETRY_MS = longArrayOf(1000, 2000, 5000, 10_000, 30_000)
        private const val ACTION_RELOAD = "com.tenezis.pocpro.RELOAD"
        private const val ACTION_JOIN = "com.tenezis.pocpro.JOIN"
        private const val ACTION_CONTACTS = "com.tenezis.pocpro.CONTACTS"
        private const val ACTION_CALL = "com.tenezis.pocpro.CALL"
        private const val ACTION_HANG_UP = "com.tenezis.pocpro.HANG_UP"
        private const val ACTION_ALIVE = "com.tenezis.pocpro.ALIVE"
        private const val ACTION_REPLAY = "com.tenezis.pocpro.REPLAY"
        private const val ACTION_STOP_REPLAY = "com.tenezis.pocpro.STOP_REPLAY"
        private const val ACTION_DISMISS_MISSED = "com.tenezis.pocpro.DISMISS_MISSED"
        private const val RESUME_MS = 1000L
        private const val MISSED_GROUP = "manques_groupe" // repère des messages manqués, gardé au redémarrage
        private const val MISSED_HEARD = "manques_entendu"
        private const val FORGET_MS = 60_000L
        private const val LONE_WORKER = "isole" // minutes, gardées pour suivre même sans réseau
        private const val ACTION_READ = "com.tenezis.pocpro.READ"
        private const val ACTION_DUTY = "com.tenezis.pocpro.DUTY"
        private const val EXTRA_OFF = "off"
        private const val OFF_DUTY = "hors_service"
        private const val ACTION_TEXT = "com.tenezis.pocpro.TEXT"
        private const val EXTRA_GROUP = "group"
        private const val EXTRA_TEXT = "text"
        private const val EXTRA_TEXT_ID = "text_id"
        private const val TEXT_RESEND_MS = 5000L
        private const val LATE_MS = 120_000L
        private const val EXTRA_CONTACT = "contact"
        private const val REMIND_MS = 60_000L
        private const val RING_MS = 5000L
        private const val SCREEN_MS = 15_000L
        private const val HOT_MS = 120_000L // après la dernière parole : la suite de la conversation reste instantanée
        private const val TRAFFIC_MS = 3000L // éveillée après une réception, le temps de la traiter
        private const val LEARN_M = 30f
        private const val LEARN_MS = 15 * 60_000L
        private const val SCAN_MAX_MS = 4 * 60_000L // plus ancien : le serveur n'en veut plus
        private const val HISTORY = 20 // messages lus que l'on peut relire depuis le menu
        private const val KEEPALIVE_REPLY_MS = 10_000L
        private const val LEGACY_KEEPALIVE_MS = 20_000L // serveur ancien : la radio ne dort pas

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

        /** Demande qui peut être appelé ; la réponse arrive dans [PttState.onContacts]. */
        fun contacts(context: Context) {
            context.startService(Intent(context, PttService::class.java).setAction(ACTION_CONTACTS))
        }

        fun call(context: Context, contact: Contact) {
            context.startService(
                Intent(context, PttService::class.java).setAction(ACTION_CALL).putExtra(EXTRA_CONTACT, contact.session),
            )
        }

        /** Ferme un message reçu et le signale comme lu. */
        fun read(context: Context, text: Long) {
            context.startService(
                Intent(context, PttService::class.java).setAction(ACTION_READ).putExtra(EXTRA_TEXT_ID, text),
            )
        }

        /** Écrit à un groupe, ou à l'expéditeur du message [reply]. */
        fun sendText(context: Context, text: String, group: Int, reply: Long) {
            context.startService(
                Intent(context, PttService::class.java).setAction(ACTION_TEXT)
                    .putExtra(EXTRA_TEXT, text).putExtra(EXTRA_GROUP, group).putExtra(EXTRA_TEXT_ID, reply),
            )
        }

        /** Une touche de l'écran : compte comme une activité pour le travailleur isolé. */
        fun alive(context: Context) {
            context.startService(Intent(context, PttService::class.java).setAction(ACTION_ALIVE))
        }

        /** Rejoue les messages manqués. */
        fun replay(context: Context) {
            context.startService(Intent(context, PttService::class.java).setAction(ACTION_REPLAY))
        }

        fun stopReplay(context: Context) {
            context.startService(Intent(context, PttService::class.java).setAction(ACTION_STOP_REPLAY))
        }

        /** Oublie les messages manqués sans les écouter. */
        fun dismissMissed(context: Context) {
            context.startService(Intent(context, PttService::class.java).setAction(ACTION_DISMISS_MISSED))
        }

        /** Met l'agent hors service (GPS coupé) ou le remet en service. */
        fun setOffDuty(context: Context, off: Boolean) {
            context.startService(Intent(context, PttService::class.java).setAction(ACTION_DUTY).putExtra(EXTRA_OFF, off))
        }

        fun hangUp(context: Context) {
            context.startService(Intent(context, PttService::class.java).setAction(ACTION_HANG_UP))
        }
    }
}
