package com.tenezis.pocpro

import android.Manifest
import android.app.Activity
import android.content.pm.PackageManager
import android.os.Bundle
import android.view.KeyEvent
import android.view.View
import android.widget.TextView

/**
 * Écran unique : état, groupe et activité. Haut et bas parcourent les groupes, OK choisit.
 * OK sans choix en cours propose d'appeler quelqu'un ; pendant un appel, il raccroche.
 */
class MainActivity : Activity() {
    private lateinit var root: View
    private lateinit var status: TextView
    private lateinit var group: TextView
    private lateinit var activity: TextView

    /** Groupe affiché pendant le choix, avant validation ; null sinon. */
    private var browsing: Group? = null

    /** Position dans la liste des contacts, quand elle est affichée. */
    private var contact = 0
    private val stopBrowsing = Runnable {
        browsing = null
        contact = 0
        PttState.current = PttState.current.copy(contacts = emptyList())
        render()
    }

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
        root.removeCallbacks(stopBrowsing)
        stopBrowsing.run()
        PttState.onChange = null
        super.onStop()
    }

    override fun onKeyDown(code: Int, event: KeyEvent): Boolean {
        when (code) {
            KeyEvent.KEYCODE_DPAD_UP -> browse(-1)
            KeyEvent.KEYCODE_DPAD_DOWN -> browse(1)
            KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_DPAD_CENTER -> {
                val state = PttState.current
                val group = browsing
                val called = state.contacts.getOrNull(contact)
                root.removeCallbacks(stopBrowsing)
                stopBrowsing.run()
                when {
                    event.repeatCount > 0 -> {} // touche maintenue
                    called != null -> PttService.call(this, called)
                    group != null -> PttService.join(this, group.id)
                    state.call != null -> PttService.hangUp(this)
                    state.connection == Connection.CONNECTED -> {
                        PttService.contacts(this)
                        root.postDelayed(stopBrowsing, CHOICE_MS)
                    }
                }
            }
            KeyEvent.KEYCODE_BACK -> {
                if (browsing == null && PttState.current.contacts.isEmpty()) return super.onKeyDown(code, event)
                root.removeCallbacks(stopBrowsing)
                stopBrowsing.run()
            }
            else -> return super.onKeyDown(code, event)
        }
        return true
    }

    private fun browse(step: Int) {
        val state = PttState.current
        if (state.connection != Connection.CONNECTED) return
        if (state.contacts.isNotEmpty()) {
            contact = Math.floorMod(contact + step, state.contacts.size)
        } else {
            if (state.groups.size < 2 || state.call != null) return
            val from = state.groups.indexOfFirst { it.id == (browsing?.id ?: state.group) }
            browsing = state.groups[Math.floorMod(from + step, state.groups.size)]
        }
        root.removeCallbacks(stopBrowsing)
        root.postDelayed(stopBrowsing, CHOICE_MS)
        render()
    }

    private fun render() {
        val state = PttState.current
        val connected = state.connection == Connection.CONNECTED
        val called = state.contacts.getOrNull(contact)
        status.text = if (called != null) getString(R.string.call_whom) else if (state.call != null) getString(R.string.call) else when (state.connection) {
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
            called != null -> called.label
            browsing != null -> shown?.name
            state.sos != SosState.NONE -> getString(R.string.sos)
            alarm != null -> getString(R.string.sos_from, alarm.label)
            state.call != null -> state.call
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
            state.talk == Talk.NOBODY -> getString(R.string.nobody)
            state.talk == Talk.UNREACHABLE -> getString(R.string.unreachable)
            state.talk == Talk.CALL_ENDED -> getString(R.string.call_ended)
            called != null -> getString(R.string.confirm_call)
            browsing != null -> getString(R.string.confirm_group)
            state.sos == SosState.SENDING -> getString(R.string.sos_sending)
            !connected -> ""
            state.speaker != null -> getString(R.string.speaker, state.speaker)
            state.sos == SosState.RECEIVED -> getString(R.string.sos_received)
            state.call != null -> getString(R.string.hang_up)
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

    private companion object {
        const val CHOICE_MS = 8000L
    }
}
