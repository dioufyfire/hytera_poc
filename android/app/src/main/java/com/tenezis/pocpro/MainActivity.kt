package com.tenezis.pocpro

import android.Manifest
import android.app.Activity
import android.content.pm.PackageManager
import android.os.Bundle
import android.util.TypedValue
import android.view.KeyEvent
import android.view.View
import android.widget.TextView

/**
 * Écran unique : état, groupe et activité. Haut et bas parcourent les groupes, OK choisit.
 *
 * OK sans menu ouvert : pendant un appel, raccroche ; devant un message, propose d'y répondre ; avec des
 * messages manqués, les rejoue ; sinon propose d'appeler quelqu'un ou d'écrire au groupe. Retour ferme le menu
 * ou le message, arrête le rejeu ou oublie les messages manqués.
 */
class MainActivity : Activity() {
    private class Item(val title: Int, val label: String, val action: () -> Unit)
    private class Menu(val items: List<Item>, var index: Int = 0)

    private lateinit var root: View
    private lateinit var logo: View
    private lateinit var status: TextView
    private lateinit var title: TextView
    private lateinit var activity: TextView

    private var menu: Menu? = null
    private var shownText = 0L // message affiché, 0 : aucun
    private val closeMenu = Runnable { open(null) }

    override fun onCreate(saved: Bundle?) {
        super.onCreate(saved)
        setContentView(R.layout.main)
        root = findViewById(R.id.root)
        logo = findViewById(R.id.logo)
        status = findViewById(R.id.status)
        title = findViewById(R.id.title)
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
        PttState.onContacts = ::openContacts
        render()
        // Une nouvelle configuration déposée par ADB est prise en compte à l'ouverture.
        if (Config.isWaiting(this)) PttService.reload(this) else PttService.start(this)
    }

    override fun onStop() {
        PttState.onChange = null
        PttState.onContacts = null
        root.removeCallbacks(closeMenu)
        menu = null
        super.onStop()
    }

    override fun onKeyDown(code: Int, event: KeyEvent): Boolean {
        if (event.repeatCount == 0) PttService.alive(this) // travailleur isolé : la personne va bien
        if (PttState.current.askAlive) return true // la touche répond à la question, rien d'autre
        when (code) {
            KeyEvent.KEYCODE_DPAD_UP -> move(-1)
            KeyEvent.KEYCODE_DPAD_DOWN -> move(1)
            KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_DPAD_CENTER -> if (event.repeatCount == 0) confirm()
            KeyEvent.KEYCODE_BACK -> {
                val text = PttState.current.shownText()
                when {
                    menu != null -> open(null)
                    text != null -> PttService.read(this, text.id)
                    PttState.current.replaying != null -> PttService.stopReplay(this)
                    PttState.current.missed > 0 -> PttService.dismissMissed(this)
                    else -> return super.onKeyDown(code, event)
                }
            }
            else -> return super.onKeyDown(code, event)
        }
        return true
    }

    private fun confirm() {
        val state = PttState.current
        val chosen = menu?.run { items[index] }
        val text = state.shownText()
        open(null)
        when {
            chosen != null -> chosen.action()
            state.replaying != null -> PttService.stopReplay(this)
            state.call != null -> PttService.hangUp(this)
            text != null -> openReplies(text)
            state.missed > 0 && state.connection == Connection.CONNECTED -> PttService.replay(this)
            state.connection == Connection.CONNECTED -> PttService.contacts(this)
        }
    }

    private fun move(step: Int) {
        val state = PttState.current
        val menu = menu
        when {
            menu != null -> {
                menu.index = Math.floorMod(menu.index + step, menu.items.size)
                open(menu)
            }
            state.shownText() != null -> {
                title.scrollTo(0, (title.scrollY + step * 2 * title.lineHeight).coerceIn(0, hiddenHeight()))
                render()
            }
            state.connection != Connection.CONNECTED || state.groups.size < 2 || state.call != null -> {}
            else -> {
                val items = state.groups.map { Item(R.string.choose_group, it.name) { PttService.join(this, it.id) } }
                val from = state.groups.indexOfFirst { it.id == state.group }
                open(Menu(items, Math.floorMod(from + step, items.size)))
            }
        }
    }

    // --- Menus ---

    private fun open(next: Menu?) {
        menu = next
        root.removeCallbacks(closeMenu)
        if (next != null) root.postDelayed(closeMenu, MENU_MS)
        render()
    }

    private fun openContacts(contacts: List<Contact>) {
        val state = PttState.current
        if (state.call != null || state.shownText() != null) return // arrivé entre-temps
        val items = contacts.map { Item(R.string.call_whom, it.label) { PttService.call(this, it) } }.toMutableList()
        if (state.quickTexts.isNotEmpty() && state.group != 0) {
            items += Item(R.string.write, getString(R.string.write_group)) { openTexts(R.string.write_group, emptyList(), group = state.group) }
        }
        if (items.isNotEmpty()) open(Menu(items))
    }

    private fun openReplies(text: TextMessage) {
        val close = Item(R.string.reply, getString(R.string.no_reply)) { PttService.read(this, text.id) }
        openTexts(R.string.reply, listOf(close), reply = text.id)
    }

    private fun openTexts(title: Int, first: List<Item>, group: Int = 0, reply: Long = 0) {
        val items = first + PttState.current.quickTexts.map {
            Item(title, it) {
                PttService.sendText(this, it, group, reply)
                if (reply != 0L) PttService.read(this, reply)
            }
        }
        open(Menu(items))
    }

    // --- Affichage ---

    /** Message à lire. Un appel ou notre SOS passe avant. */
    private fun PttState.shownText() = texts.firstOrNull().takeIf { call == null && sos == SosState.NONE && !askAlive }

    /** Hauteur du texte qui dépasse de l'écran. */
    private fun hiddenHeight() = ((title.layout?.height ?: 0) - title.height).coerceAtLeast(0)

    private fun render() {
        val state = PttState.current
        val connected = state.connection == Connection.CONNECTED
        val alarm = state.alarms.lastOrNull()
        if (state.askAlive && menu != null) {
            menu = null // la question passe avant
            root.removeCallbacks(closeMenu)
        }
        val menu = menu
        val text = state.shownText().takeIf { menu == null }
        val group = state.groups.firstOrNull { it.id == state.group }
        showText(text)

        status.text = when {
            menu != null -> getString(menu.items[menu.index].title)
            state.askAlive -> getString(R.string.lone_worker)
            state.call != null -> getString(R.string.call)
            state.replaying != null -> getString(R.string.missed_title)
            text != null && alarm != null -> getString(R.string.sos_from, alarm.label) // reste visible
            text != null -> listOfNotNull(text.label, state.groups.firstOrNull { it.id == text.group }?.name).joinToString(" · ")
            else -> when (state.connection) {
                Connection.NOT_CONFIGURED -> getString(R.string.not_configured)
                Connection.CONNECTING -> getString(R.string.connecting)
                Connection.REFUSED -> getString(R.string.refused)
                Connection.REPLACED -> getString(R.string.replaced)
                Connection.BAD_CERTIFICATE -> getString(R.string.bad_certificate)
                Connection.CONNECTED -> getString(R.string.connected, state.online)
            }
        }
        title.text = when {
            menu != null -> menu.items[menu.index].label
            state.askAlive -> getString(R.string.ask_alive)
            text != null -> text.text
            state.sos != SosState.NONE -> getString(R.string.sos)
            alarm != null -> getString(R.string.sos_from, alarm.label)
            state.call != null -> state.call
            state.replaying != null -> state.replaying
            group != null -> group.name
            connected && state.groups.isEmpty() -> getString(R.string.no_group)
            else -> getString(R.string.app_name)
        }
        activity.text = when {
            state.askAlive -> getString(R.string.press_key)
            state.talk != Talk.NONE -> getString(state.talk.label)
            menu != null -> getString(R.string.confirm)
            state.sos == SosState.SENDING -> getString(R.string.sos_sending)
            connected && state.speaker != null && state.announce -> getString(R.string.announce, state.speaker)
            connected && state.speaker != null -> getString(R.string.speaker, state.speaker)
            text != null -> getString(if (title.scrollY < hiddenHeight()) R.string.more else R.string.next)
            state.replaying != null -> getString(R.string.replay_stop)
            !connected -> ""
            state.missed > 0 && state.call == null && state.sos == SosState.NONE -> resources.getQuantityString(R.plurals.missed, state.missed, state.missed)
            state.sos == SosState.RECEIVED -> getString(R.string.sos_received)
            state.call != null -> getString(R.string.hang_up)
            else -> getString(R.string.idle)
        }
        val color = when {
            state.talk == Talk.TALKING -> R.color.talking
            state.speaker != null || state.replaying != null -> R.color.receiving
            state.askAlive || state.sos != SosState.NONE || alarm != null -> R.color.alarm
            text != null || state.missed > 0 && state.call == null -> R.color.message
            else -> R.color.idle
        }
        root.setBackgroundColor(getColor(color))
        logo.visibility = if (color == R.color.idle) View.VISIBLE else View.INVISIBLE // ne gêne pas la lecture d'une alerte
    }

    /** Un message s'affiche en plus petit et peut défiler ; le reste tient sur deux lignes. */
    private fun showText(text: TextMessage?) {
        val id = text?.id ?: 0
        if (id == shownText) return
        shownText = id
        title.maxLines = if (text != null) Int.MAX_VALUE else 2
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, if (text != null) 20f else 28f)
        title.scrollTo(0, 0)
        title.post { if (shownText != 0L) render() } // une fois la hauteur du texte connue
    }

    private companion object {
        const val MENU_MS = 8000L
    }
}
