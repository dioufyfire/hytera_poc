package com.tenezis.pocpro

import android.Manifest
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.media.AudioManager
import android.net.ConnectivityManager
import android.os.BatteryManager
import android.os.Bundle
import android.text.TextUtils
import android.util.TypedValue
import android.view.KeyEvent
import android.view.View
import android.widget.TextView
import java.net.URI

/**
 * Écran unique de la radio, pensé pour la PNC360S : 160x128, sans tactile.
 *
 * Touches : Menu / OK (en haut à gauche) ouvre le menu et valide, Retour (en haut à droite) revient en arrière,
 * haut et bas font défiler les menus et, sur l'écran principal, changent de groupe. Le bas de l'écran rappelle ce
 * que font Menu / OK (à gauche) et Retour (à droite).
 *
 * Menu / OK hors menu : pendant un appel, raccroche ; devant un message, propose d'y répondre ; pendant le rejeu,
 * l'arrête ; sinon ouvre le menu (Voice Replay, Contacts, Messages, Groupes, Paramètres). Retour ferme le menu ou
 * remonte d'un niveau, ferme le message, arrête le rejeu ou oublie les messages manqués.
 */
class MainActivity : Activity() {
    private class Item(val label: String, val action: (Menu) -> Unit = {})

    /**
     * Une liste à parcourir. [parent] : menu où revient Retour. [onMove] : appelé à chaque défilement, pour un
     * réglage qui s'entend tout de suite. [onBack] : appelé par Retour, pour annuler ce réglage.
     */
    private class Menu(
        val title: String,
        val items: List<Item>,
        var index: Int = 0,
        val parent: Menu? = null,
        val small: Boolean = false, // textes longs : plus petits, sur trois lignes
        val timeoutMs: Long = MENU_MS,
        val onMove: ((Int) -> Unit)? = null,
        val onBack: (() -> Unit)? = null,
    )

    private lateinit var root: View
    private lateinit var logo: View
    private lateinit var status: TextView
    private lateinit var title: TextView
    private lateinit var activity: TextView
    private lateinit var softLeft: TextView
    private lateinit var softRight: TextView

    private var menu: Menu? = null
    private var contactsFrom: Menu? = null // menu qui attend la liste des contacts
    private var viewing: TextMessage? = null // message déjà lu, rouvert depuis Messages
    private var viewingFrom: Menu? = null
    private var shownText = 0L // message affiché, 0 : aucun
    private var titleSize = 0f
    private val closeMenu = Runnable {
        menu?.let(::cancel)
        open(null)
    }

    override fun onCreate(saved: Bundle?) {
        super.onCreate(saved)
        setContentView(R.layout.main)
        root = findViewById(R.id.root)
        logo = findViewById(R.id.logo)
        status = findViewById(R.id.status)
        title = findViewById(R.id.title)
        activity = findViewById(R.id.activity)
        softLeft = findViewById(R.id.soft_left)
        softRight = findViewById(R.id.soft_right)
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
        menu?.let(::cancel)
        menu = null
        contactsFrom = null
        viewing = null
        super.onStop()
    }

    override fun onKeyDown(code: Int, event: KeyEvent): Boolean {
        if (event.repeatCount == 0) PttService.alive(this) // travailleur isolé : la personne va bien
        if (PttState.current.askAlive) return true // la touche répond à la question, rien d'autre
        when (code) {
            KeyEvent.KEYCODE_DPAD_UP -> move(-1)
            KeyEvent.KEYCODE_DPAD_DOWN -> move(1)
            KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_MENU, KeyEvent.KEYCODE_SOFT_LEFT ->
                if (event.repeatCount == 0) confirm()
            KeyEvent.KEYCODE_BACK, KeyEvent.KEYCODE_SOFT_RIGHT -> if (!back() && code == KeyEvent.KEYCODE_BACK) {
                return super.onKeyDown(code, event)
            }
            else -> return super.onKeyDown(code, event)
        }
        return true
    }

    /** Retour. Faux s'il n'y avait rien à fermer. */
    private fun back(): Boolean {
        val state = PttState.current
        val menu = menu
        val text = state.shownText()
        when {
            menu != null -> {
                cancel(menu)
                open(menu.parent)
            }
            viewing != null -> {
                viewing = null
                open(viewingFrom)
            }
            text != null -> PttService.read(this, text.id)
            state.replaying != null -> PttService.stopReplay(this)
            state.missed > 0 -> PttService.dismissMissed(this)
            else -> return false
        }
        return true
    }

    private fun confirm() {
        val state = PttState.current
        val menu = menu
        val text = state.shownText()
        val read = viewing
        when {
            menu != null -> {
                open(null)
                menu.items[menu.index].action(menu)
            }
            state.replaying != null -> PttService.stopReplay(this)
            state.call != null -> PttService.hangUp(this)
            read != null -> openReplies(read)
            text != null -> openReplies(text)
            else -> open(mainMenu())
        }
    }

    private fun move(step: Int) {
        val state = PttState.current
        val menu = menu
        when {
            menu != null -> {
                menu.index = Math.floorMod(menu.index + step, menu.items.size)
                menu.onMove?.invoke(menu.index)
                open(menu)
            }
            viewing != null || state.shownText() != null -> {
                title.scrollTo(0, (title.scrollY + step * 2 * title.lineHeight).coerceIn(0, hiddenHeight()))
                render()
            }
            state.connection != Connection.CONNECTED || state.groups.size < 2 || state.call != null -> {}
            else -> { // écran principal : le groupe suivant, à valider par OK
                val from = state.groups.indexOfFirst { it.id == state.group }
                open(groupMenu(null, Math.floorMod(from + step, state.groups.size)))
            }
        }
    }

    // --- Menus ---

    private fun open(next: Menu?) {
        menu = next
        root.removeCallbacks(closeMenu)
        if (next != null) root.postDelayed(closeMenu, next.timeoutMs)
        render()
    }

    /** Annule le réglage en cours d'un menu fermé sans OK. */
    private fun cancel(menu: Menu) {
        menu.onBack?.invoke()
    }

    private fun mainMenu(): Menu {
        val state = PttState.current
        val connected = state.connection == Connection.CONNECTED
        val items = mutableListOf<Item>()
        if (state.missed > 0 && connected) {
            items += Item(getString(R.string.menu_replay, state.missed)) { PttService.replay(this) }
        }
        if (connected) {
            items += Item(getString(R.string.menu_contacts)) { askContacts(it) }
        }
        items += Item(getString(R.string.menu_messages)) { open(messagesMenu(it)) }
        if (connected && state.groups.isNotEmpty()) {
            items += Item(getString(R.string.menu_groups)) { from ->
                open(groupMenu(from, state.groups.indexOfFirst { it.id == PttState.current.group }.coerceAtLeast(0)))
            }
        }
        // Hors service : GPS coupé, l'agent n'est plus suivi (fin de journée, pause). Le SOS reste localisé.
        items += Item(getString(if (state.offDuty) R.string.menu_on_duty else R.string.menu_off_duty)) {
            PttService.setOffDuty(this, !PttState.current.offDuty)
            open(null)
        }
        items += Item(getString(R.string.menu_settings)) { open(settingsMenu(it)) }
        return Menu(getString(R.string.menu), items)
    }

    private fun groupMenu(parent: Menu?, index: Int): Menu {
        val state = PttState.current
        val items = state.groups.map { group ->
            val label = if (group.id == state.group) getString(R.string.current, group.name) else group.name
            Item(label) { PttService.join(this, group.id) }
        }
        // Depuis l'écran principal, le choix se ferme vite : il ne doit pas cacher qui parle.
        return Menu(getString(R.string.choose_group), items, index, parent, timeoutMs = if (parent == null) GROUP_MS else MENU_MS)
    }

    private fun askContacts(from: Menu) {
        contactsFrom = from
        open(from) // reste sur le menu le temps de la réponse
        PttService.contacts(this)
    }

    private fun openContacts(contacts: List<Contact>) {
        val from = contactsFrom ?: return
        contactsFrom = null
        if (menu !== from) return // menu fermé ou changé entre-temps
        if (contacts.isEmpty()) return // « Personne en ligne » s'affiche, le menu reste
        val items = contacts.map { contact -> Item(contact.label) { PttService.call(this, contact) } }
        open(Menu(getString(R.string.call_whom), items, parent = from))
    }

    private fun messagesMenu(parent: Menu): Menu {
        val state = PttState.current
        val items = mutableListOf<Item>()
        if (state.connection == Connection.CONNECTED && state.quickTexts.isNotEmpty() && state.group != 0 && state.call == null) {
            items += Item(getString(R.string.write_group)) { from ->
                openTexts(getString(R.string.write_group), emptyList(), from, group = state.group)
            }
        }
        items += Item(getString(R.string.received, state.history.size)) { open(historyMenu(it)) }
        return Menu(getString(R.string.menu_messages), items, parent = parent)
    }

    /** Messages déjà lus, du plus récent au plus ancien. */
    private fun historyMenu(parent: Menu): Menu {
        val history = PttState.current.history.asReversed()
        val items = if (history.isEmpty()) listOf(Item(getString(R.string.no_message)) { open(it) }) else
            history.map { text ->
                Item("${text.label} : ${text.text}") { from ->
                    viewingFrom = from
                    viewing = text
                    render()
                }
            }
        return Menu(getString(R.string.received_title), items, parent = parent, small = true)
    }

    /** Retour depuis les réponses revient au message. */
    private fun openReplies(text: TextMessage) {
        val close = Item(getString(R.string.no_reply)) { if (viewing == null) PttService.read(this, text.id) else back() }
        openTexts(getString(R.string.reply), listOf(close), null, reply = text.id)
    }

    private fun openTexts(title: String, first: List<Item>, parent: Menu?, group: Int = 0, reply: Long = 0) {
        val items = first + PttState.current.quickTexts.map { quick ->
            Item(quick) {
                PttService.sendText(this, quick, group, reply)
                if (reply != 0L) {
                    if (viewing != null) viewing = null else PttService.read(this, reply)
                }
            }
        }
        open(Menu(title, items, parent = parent))
    }

    private fun settingsMenu(parent: Menu): Menu {
        val items = listOf(
            Item(getString(R.string.volume)) { open(volumeMenu(it)) },
            Item(getString(R.string.about)) { open(aboutMenu(it)) },
        )
        return Menu(getString(R.string.menu_settings), items, parent = parent)
    }

    /** Volume du haut-parleur, entendu à chaque cran ; Retour remet l'ancien. */
    private fun volumeMenu(parent: Menu): Menu {
        val audio = getSystemService(Context.AUDIO_SERVICE) as AudioManager
        val max = audio.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
        val before = audio.getStreamVolume(AudioManager.STREAM_MUSIC)
        val items = (0..max).map { level -> Item(getString(R.string.volume_level, level, max)) { open(parent) } }
        return Menu(
            getString(R.string.volume), items, before, parent,
            onMove = { audio.setStreamVolume(AudioManager.STREAM_MUSIC, it, AudioManager.FLAG_PLAY_SOUND) },
            onBack = { audio.setStreamVolume(AudioManager.STREAM_MUSIC, before, 0) },
        )
    }

    /** Informations sur la radio, à lire avec haut et bas. */
    private fun aboutMenu(parent: Menu): Menu {
        val state = PttState.current
        val config = Config.load(this)
        val lines = listOfNotNull(
            getString(R.string.about_version, packageManager.getPackageInfo(packageName, 0).versionName),
            config?.let { if (state.name.isEmpty()) getString(R.string.about_radio, it.device) else getString(R.string.about_radio_named, state.name, it.device) },
            config?.let { getString(R.string.about_server, runCatching { URI(it.url).host }.getOrNull() ?: it.url) },
            getString(R.string.about_network, network()),
            battery()?.let { getString(R.string.about_battery, it) },
            state.groups.firstOrNull { it.id == state.group }?.let { getString(R.string.about_group, it.name) },
        )
        return Menu(getString(R.string.about), lines.map { Item(it) { from -> open(from) } }, parent = parent, small = true)
    }

    @Suppress("DEPRECATION") // activeNetworkInfo reste le plus simple sous Android 7
    private fun network(): String {
        val info = (getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager).activeNetworkInfo
        return when {
            info == null || !info.isConnected -> getString(R.string.network_none)
            info.type == ConnectivityManager.TYPE_WIFI -> getString(R.string.network_wifi)
            info.type == ConnectivityManager.TYPE_MOBILE -> getString(R.string.network_mobile)
            else -> info.typeName
        }
    }

    private fun battery(): Int? {
        val intent: Intent = registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED)) ?: return null
        val level = intent.getIntExtra(BatteryManager.EXTRA_LEVEL, -1)
        val scale = intent.getIntExtra(BatteryManager.EXTRA_SCALE, -1)
        return if (level < 0 || scale <= 0) null else level * 100 / scale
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
            menu?.let(::cancel) // la question passe avant
            menu = null
            root.removeCallbacks(closeMenu)
        }
        if (viewing != null && (state.call != null || state.sos != SosState.NONE || state.askAlive || state.texts.isNotEmpty())) {
            viewing = null // un appel, une alerte ou un nouveau message passe avant
        }
        val menu = menu
        val read = viewing.takeIf { menu == null }
        val text = read ?: state.shownText().takeIf { menu == null }
        val group = state.groups.firstOrNull { it.id == state.group }
        showText(text, small = menu?.small == true)

        status.text = when {
            menu != null -> menu.title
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
            menu != null -> if (menu.items.size > 1) getString(R.string.position, menu.index + 1, menu.items.size) else ""
            state.sos == SosState.SENDING -> getString(R.string.sos_sending)
            connected && state.speaker != null && state.announce -> getString(R.string.announce, state.speaker)
            connected && state.speaker != null -> getString(R.string.speaker, state.speaker)
            text != null -> getString(if (title.scrollY < hiddenHeight()) R.string.more else R.string.next)
            state.replaying != null -> getString(R.string.replay_stop)
            !connected -> ""
            state.missed > 0 && state.call == null && state.sos == SosState.NONE -> resources.getQuantityString(R.plurals.missed, state.missed, state.missed)
            state.sos == SosState.RECEIVED -> getString(R.string.sos_received)
            state.call != null -> getString(R.string.hang_up)
            state.offDuty -> getString(R.string.off_duty)
            else -> ""
        }
        // Bas de l'écran : ce que font les deux touches du haut.
        val main = menu == null && text == null && state.call == null && state.replaying == null
        softLeft.text = when {
            state.askAlive -> ""
            main -> getString(R.string.soft_menu)
            else -> getString(R.string.soft_ok)
        }
        val canBack = menu != null || text != null || state.replaying != null || state.missed > 0
        softRight.text = if (canBack && !state.askAlive) getString(R.string.soft_back) else ""

        val color = when {
            state.talk == Talk.TALKING -> R.color.talking
            state.speaker != null || state.replaying != null -> R.color.receiving
            state.askAlive || state.sos != SosState.NONE || alarm != null -> R.color.alarm
            text != null || state.missed > 0 && state.call == null -> R.color.message
            else -> R.color.idle
        }
        root.setBackgroundColor(getColor(color))
        logo.visibility = if (color == R.color.idle && menu == null) View.VISIBLE else View.INVISIBLE // ne gêne pas la lecture
    }

    /** Un message ou un texte long s'affiche en plus petit et peut défiler ; le reste tient sur deux lignes. */
    private fun showText(text: TextMessage?, small: Boolean) {
        val size = if (text != null || small) 20f else 28f
        if (size != titleSize) {
            titleSize = size
            title.setTextSize(TypedValue.COMPLEX_UNIT_SP, size)
        }
        val lines = when {
            text != null -> Int.MAX_VALUE
            small -> 3
            else -> 2
        }
        if (title.maxLines != lines) {
            title.maxLines = lines
            title.ellipsize = if (text != null) null else TextUtils.TruncateAt.END // un message défile, le reste se coupe
        }
        val id = text?.id ?: 0
        if (id == shownText) return
        shownText = id
        title.scrollTo(0, 0)
        title.post { if (shownText != 0L) render() } // une fois la hauteur du texte connue
    }

    private companion object {
        const val MENU_MS = 15_000L
        const val GROUP_MS = 8000L
    }
}
