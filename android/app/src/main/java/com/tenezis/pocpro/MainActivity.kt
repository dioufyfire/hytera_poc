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
        if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(arrayOf(Manifest.permission.RECORD_AUDIO), 1)
        }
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
        group.text = when {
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
            !connected -> ""
            browsing != null -> getString(R.string.confirm_group)
            state.speaker != null -> getString(R.string.speaker, state.speaker)
            else -> getString(R.string.idle)
        }
        root.setBackgroundColor(
            getColor(
                when {
                    state.talk == Talk.TALKING -> R.color.talking
                    state.speaker != null -> R.color.receiving
                    else -> R.color.idle
                },
            ),
        )
    }
}
