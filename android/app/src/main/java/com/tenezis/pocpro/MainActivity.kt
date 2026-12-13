package com.tenezis.pocpro

import android.Manifest
import android.app.Activity
import android.content.pm.PackageManager
import android.os.Bundle
import android.view.KeyEvent
import android.view.View
import android.widget.TextView

/** Écran unique : état, groupe et activité. Haut et bas parcourent les groupes, OK choisit. */
class MainActivity : Activity() {
    private lateinit var root: View
    private lateinit var status: TextView
    private lateinit var group: TextView
    private lateinit var activity: TextView

    /** Groupe affiché pendant le choix, avant validation ; null sinon. */
    private var browsing: Group? = null
    private val stopBrowsing = Runnable { browsing = null; render() }

    override fun onCreate(saved: Bundle?) {
        super.onCreate(saved)
        setContentView(R.layout.main)
        root = findViewById(R.id.root)
        status = findViewById(R.id.status)
        group = findViewById(R.id.group)
        activity = findViewById(R.id.activity)
        val missing = arrayOf(Manifest.permission.RECORD_AUDIO, Manifest.permission.ACCESS_FINE_LOCATION)
            .filter { checkSelfPermission(it) != PackageManager.PERMISSION_GRANTED }
        if (missing.isNotEmpty()) requestPermissions(missing.toTypedArray(), 1)
    }

    override fun onRequestPermissionsResult(code: Int, permissions: Array<String>, results: IntArray) {
        PttService.start(this) // pour commencer le suivi de position s'il vient d'être autorisé
    }

    override fun onStart() {
        super.onStart()
        PttState.onChange = ::render
        render()
        // Une nouvelle configuration déposée par ADB est prise en compte à l'ouverture.
        if (Config.isWaiting(this)) PttService.reload(this) else PttService.start(this)
    }

    override fun onStop() {
        PttState.onChange = null
        super.onStop()
    }

    override fun onKeyDown(code: Int, event: KeyEvent): Boolean {
        when (code) {
            KeyEvent.KEYCODE_DPAD_UP -> browse(-1)
            KeyEvent.KEYCODE_DPAD_DOWN -> browse(1)
            KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_DPAD_CENTER -> {
                browsing?.let { PttService.join(this, it.id) }
                root.removeCallbacks(stopBrowsing)
                stopBrowsing.run()
            }
            else -> return super.onKeyDown(code, event)
        }
        return true
    }

    private fun browse(step: Int) {
        val state = PttState.current
        if (state.connection != Connection.CONNECTED || state.groups.size < 2) return
        val from = state.groups.indexOfFirst { it.id == (browsing?.id ?: state.group) }
        browsing = state.groups[Math.floorMod(from + step, state.groups.size)]
        root.removeCallbacks(stopBrowsing)
        root.postDelayed(stopBrowsing, 5000)
        render()
    }

    private fun render() {
        val state = PttState.current
        val connected = state.connection == Connection.CONNECTED
        status.text = when (state.connection) {
            Connection.NOT_CONFIGURED -> getString(R.string.not_configured)
            Connection.CONNECTING -> getString(R.string.connecting)
            Connection.REFUSED -> getString(R.string.refused)
            Connection.REPLACED -> getString(R.string.replaced)
            Connection.BAD_CERTIFICATE -> getString(R.string.bad_certificate)
            Connection.CONNECTED -> getString(R.string.connected, state.online)
        }
        val shown = browsing ?: state.groups.firstOrNull { it.id == state.group }
        val alarm = state.alarms.lastOrNull()
        group.text = when {
            browsing != null -> shown?.name
            state.sos != SosState.NONE -> getString(R.string.sos)
            alarm != null -> getString(R.string.sos_from, alarm.label)
            shown != null -> shown.name
            connected && state.groups.isEmpty() -> getString(R.string.no_group)
            else -> getString(R.string.app_name)
        }
        activity.text = when {
            state.talk == Talk.WAITING -> getString(R.string.wait)
            state.talk == Talk.TALKING -> getString(R.string.talk)
            state.talk == Talk.DENIED -> getString(R.string.denied)
            state.talk == Talk.CUT -> getString(R.string.cut)
            state.talk == Talk.MIC_ERROR -> getString(R.string.mic_error)
            browsing != null -> getString(R.string.confirm_group)
            state.sos == SosState.SENDING -> getString(R.string.sos_sending)
            !connected -> ""
            state.speaker != null -> getString(R.string.speaker, state.speaker)
            state.sos == SosState.RECEIVED -> getString(R.string.sos_received)
            else -> getString(R.string.idle)
        }
        root.setBackgroundColor(
            getColor(
                when {
                    state.talk == Talk.TALKING -> R.color.talking
                    state.speaker != null -> R.color.receiving
                    state.sos != SosState.NONE || alarm != null -> R.color.alarm
                    else -> R.color.idle
                },
            ),
        )
    }
}
