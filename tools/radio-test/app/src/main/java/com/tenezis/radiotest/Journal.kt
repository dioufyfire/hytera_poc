package com.tenezis.radiotest

import android.util.Log

/** Journal commun au service et à l'écran, aussi écrit dans logcat (tag "RadioTest"). */
object Journal {
    private val lines = ArrayDeque<String>()

    /** Appelé à chaque nouvelle ligne, depuis n'importe quel thread. */
    @Volatile var onChange: (() -> Unit)? = null

    fun add(text: String) {
        Log.i("RadioTest", text)
        synchronized(lines) {
            lines.addLast(text)
            while (lines.size > 8) lines.removeFirst()
        }
        onChange?.invoke()
    }

    fun text(): String = synchronized(lines) { lines.joinToString("\n") }
}
