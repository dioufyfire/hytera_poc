package com.tenezis.radiotest

import android.Manifest
import android.app.Activity
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Bundle
import android.view.KeyEvent
import android.widget.TextView
import kotlin.concurrent.thread

/** Affiche le journal et les touches reçues ; lance les tests demandés par ADB (voir README). */
class MainActivity : Activity() {
    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        val view = TextView(this).apply { textSize = 10f; setPadding(2, 2, 2, 2) }
        setContentView(view)
        Journal.onChange = { runOnUiThread { view.text = Journal.text() } }
        if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(arrayOf(Manifest.permission.RECORD_AUDIO), 1)
        }
        startService(Intent(this, KeyService::class.java))
        handle(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handle(intent)
    }

    override fun onDestroy() {
        Journal.onChange = null
        super.onDestroy()
    }

    private fun handle(intent: Intent) {
        val host = intent.getStringExtra("host")
        when (val test = intent.getStringExtra("test")) {
            "audio" -> {
                val rate = intent.getIntExtra("rate", RATE)
                val fast = intent.getBooleanExtra("fast", false)
                thread { AudioLatency(Journal::add).run(rate, fast) }
            }
            "udp", "voice", "e2e" -> {
                if (host == null) return Journal.add("extra host manquant")
                when (test) {
                    "udp" -> thread { UdpLatency(Journal::add).run(host, intent.getIntExtra("port", 50000)) }
                    "voice" -> startService(Intent(this, KeyService::class.java).putExtra("host", host))
                    "e2e" -> thread { VoiceLatency(applicationContext, Journal::add).run(host) }
                }
            }
        }
    }

    override fun dispatchKeyEvent(e: KeyEvent): Boolean {
        if (e.repeatCount == 0) {
            val dir = if (e.action == KeyEvent.ACTION_DOWN) "DOWN" else "UP"
            Journal.add("$dir ${KeyEvent.keyCodeToString(e.keyCode)} code=${e.keyCode} scan=${e.scanCode}")
        }
        // « Retour » ne ferme pas l'app pendant les essais.
        return e.keyCode == KeyEvent.KEYCODE_BACK || super.dispatchKeyEvent(e)
    }
}
