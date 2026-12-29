package com.tenezis.superviseur

import android.Manifest
import android.annotation.SuppressLint
import android.app.Activity
import android.app.DownloadManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.graphics.Color
import android.net.Uri
import android.net.http.SslError
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.text.InputType
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.WindowInsets
import android.view.WindowInsetsController
import android.widget.FrameLayout
import android.view.inputmethod.EditorInfo
import android.webkit.CookieManager
import android.webkit.JavascriptInterface
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.SslErrorHandler
import android.webkit.URLUtil
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView
import android.widget.Toast

/**
 * L'app du superviseur affiche la console web du serveur : chaque fonction de la console y est donc
 * tout de suite. Ce que le web fait mal reste ici : la veille des SOS écran éteint (WatchService),
 * le micro, les fichiers, les téléchargements, le bouton PTT physique et l'écoute en arrière-plan.
 */
class MainActivity : Activity() {
    private var web: WebView? = null
    private var pendingMic: PermissionRequest? = null
    private var pendingFiles: ValueCallback<Array<Uri>>? = null
    private var pttDown = false
    @Volatile private var voiceOn = false // un groupe, un appel ou une annonce est ouvert dans la console
    private var keptListening = false // le téléphone est gardé éveillé pour l'écoute hors de l'écran

    /**
     * Cadre de l'écran : depuis Android 15, l'app dessine sous la barre d'état et la barre de navigation.
     * Ce cadre garde le contenu entre les deux, et sa couleur remplit la place de la barre d'état.
     */
    private val root by lazy {
        FrameLayout(this).apply {
            setOnApplyWindowInsetsListener { v, insets ->
                if (Build.VERSION.SDK_INT >= 30) {
                    val bars = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.ime())
                    v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
                }
                insets
            }
        }
    }

    private fun show(content: View, color: Int) {
        if (content.parent !== root) { root.removeAllViews(); root.addView(content) }
        root.setBackgroundColor(color)
        if (root.parent == null) {
            if (Build.VERSION.SDK_INT >= 30) window.setDecorFitsSystemWindows(false) // même affichage sur toutes les versions
            @Suppress("DEPRECATION") window.statusBarColor = Color.TRANSPARENT // la couleur du cadre se voit dessous
            @Suppress("DEPRECATION") window.navigationBarColor = Color.TRANSPARENT
            setContentView(root)
        }
        // Icônes de la barre d'état sombres sur fond clair, claires sur fond foncé
        val light = Color.luminance(color) > 0.5f
        if (Build.VERSION.SDK_INT >= 30) window.insetsController?.setSystemBarsAppearance(
            if (light) WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS else 0, WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS)
        root.requestApplyInsets()
    }

    /** La barre d'état prend la couleur de la bannière de la console (couleur du client). */
    private fun matchBanner(view: WebView) {
        view.evaluateJavascript("(() => { const e = document.querySelector('.top, .login-brand'); return e ? getComputedStyle(e).backgroundColor : '' })()") { value ->
            val rgb = Regex("[0-9]+").findAll(value ?: "").map { it.value.toInt() }.toList()
            if (rgb.size >= 3 && web === view) show(view, Color.rgb(rgb[0], rgb[1], rgb[2]))
        }
    }

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        val server = Server.get(this)
        if (server == null) showSetup(null) else open(server)
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), ASK_NOTIFY)
        }
    }

    /** Premier lancement, ou adresse à corriger : un seul champ. */
    private fun showSetup(error: String?) {
        web?.destroy()
        web = null
        voiceOn = false
        listen()
        val pad = (24 * resources.displayMetrics.density).toInt()
        val title = TextView(this).apply { text = "PoC Pro Superviseur"; textSize = 24f; setTextColor(Color.BLACK) }
        val hint = TextView(this).apply { text = "Adresse du serveur de la console"; textSize = 16f; setPadding(0, pad, 0, pad / 3) }
        val field = EditText(this).apply {
            setText(Server.get(this@MainActivity) ?: "")
            setHint("pocpro.tenezis.pro")
            inputType = InputType.TYPE_TEXT_VARIATION_URI
            imeOptions = EditorInfo.IME_ACTION_GO
            setSingleLine()
        }
        val problem = TextView(this).apply { text = error ?: ""; setTextColor(Color.rgb(179, 38, 30)); setPadding(0, pad / 3, 0, 0) }
        val go = Button(this).apply { text = "Se connecter" }
        val submit = {
            val url = Server.clean(field.text.toString())
            if (url == null) problem.text = "Saisissez l'adresse du serveur, par exemple pocpro.tenezis.pro."
            else { Server.set(this, url); open(url) }
        }
        go.setOnClickListener { submit() }
        field.setOnEditorActionListener { _, _, _ -> submit(); true }
        show(LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(pad, pad, pad, pad)
            addView(title); addView(hint); addView(field); addView(problem); addView(go)
        }, Color.WHITE)
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun open(server: String) {
        WatchService.start(this)
        CookieManager.getInstance().setAcceptCookie(true)
        val view = WebView(this)
        web = view
        view.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            mediaPlaybackRequiresUserGesture = false // la sirène SOS doit sonner sans toucher l'écran
            userAgentString = "$userAgentString PocProSuperviseur/${packageManager.getPackageInfo(packageName, 0).versionName}"
        }
        keepRenderer(view)
        view.addJavascriptInterface(Bridge(), "PocProApp")
        view.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(v: WebView, request: WebResourceRequest): Boolean {
                if (request.url.host == Uri.parse(server).host) return false
                runCatching { startActivity(Intent(Intent.ACTION_VIEW, request.url)) } // lien externe : le navigateur
                return true
            }

            override fun onPageFinished(v: WebView, url: String) {
                // La couleur du client arrive juste après la page : on la relit un peu plus tard aussi
                matchBanner(v)
                v.postDelayed({ matchBanner(v) }, 1500)
            }

            override fun onReceivedError(v: WebView, request: WebResourceRequest, error: WebResourceError) {
                if (request.isForMainFrame) showSetup("Le serveur ne répond pas (${error.description}). Vérifiez l'adresse et le réseau.")
            }

            override fun onRenderProcessGone(v: WebView, detail: RenderProcessGoneDetail): Boolean {
                // Android a arrêté la console (app en arrière-plan, mémoire) : on la recharge au lieu de fermer l'app
                if (web === v) { web = null; voiceOn = false; listen(); v.destroy(); open(server) }
                return true
            }

            override fun onReceivedSslError(v: WebView, handler: SslErrorHandler, error: SslError) {
                // Certificat refusé, sauf sur un serveur d'essai local (certificat de développement)
                if (Server.local(error.url)) handler.proceed()
                else { handler.cancel(); showSetup("Le certificat du serveur n'est pas valide.") }
            }
        }
        view.webChromeClient = object : WebChromeClient() {
            override fun onPermissionRequest(request: PermissionRequest) {
                if (PermissionRequest.RESOURCE_AUDIO_CAPTURE !in request.resources) return request.deny()
                if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED) {
                    request.grant(arrayOf(PermissionRequest.RESOURCE_AUDIO_CAPTURE))
                } else {
                    pendingMic = request
                    requestPermissions(arrayOf(Manifest.permission.RECORD_AUDIO), ASK_MIC)
                }
            }

            override fun onShowFileChooser(v: WebView, callback: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
                pendingFiles?.onReceiveValue(null)
                pendingFiles = callback
                return runCatching { startActivityForResult(params.createIntent(), ASK_FILE) }.isSuccess.also { if (!it) pendingFiles = null }
            }
        }
        view.setDownloadListener { url, agent, disposition, mime, _ ->
            if (!url.startsWith("http")) return@setDownloadListener // les rapports s'enregistrent par l'impression, voir le README
            val name = URLUtil.guessFileName(url, disposition, mime)
            val request = DownloadManager.Request(Uri.parse(url))
                .addRequestHeader("Cookie", CookieManager.getInstance().getCookie(url))
                .addRequestHeader("User-Agent", agent)
                .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
                .setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, name)
            getSystemService(DownloadManager::class.java).enqueue(request)
            Toast.makeText(this, "Téléchargement de $name", Toast.LENGTH_SHORT).show()
        }
        show(view, Color.rgb(14, 116, 144))
        view.loadUrl(server)
    }

    /** Ce que la console demande à l'app (voir console-web/src/app.ts). Appelé hors du fil de l'écran. */
    private inner class Bridge {
        @JavascriptInterface fun backgroundListening(): Boolean = Server.background(this@MainActivity)

        @JavascriptInterface fun setBackgroundListening(on: Boolean) = runOnUiThread {
            Server.setBackground(this@MainActivity, on)
            web?.let(::keepRenderer)
            listen()
        }

        @JavascriptInterface fun voice(on: Boolean) = runOnUiThread {
            voiceOn = on
            listen()
        }
    }

    /**
     * Hors de l'écran, Android baisse la priorité de la console et la met en pause : l'écoute se coupe.
     * Avec l'écoute en arrière-plan, elle garde la priorité de l'app, que la veille tient au premier plan.
     */
    private fun keepRenderer(v: WebView) =
        v.setRendererPriorityPolicy(WebView.RENDERER_PRIORITY_IMPORTANT, !Server.background(this))

    /** Garde le téléphone éveillé seulement si une voix est ouverte, l'app hors de l'écran et l'option choisie. */
    private fun listen() {
        val want = web != null && voiceOn && !visible && Server.background(this)
        if (want == keptListening) return
        keptListening = want
        WatchService.listen(this, want)
    }

    override fun onRequestPermissionsResult(code: Int, permissions: Array<String>, results: IntArray) {
        if (code != ASK_MIC) return
        val request = pendingMic ?: return
        pendingMic = null
        if (results.firstOrNull() == PackageManager.PERMISSION_GRANTED) request.grant(arrayOf(PermissionRequest.RESOURCE_AUDIO_CAPTURE))
        else request.deny()
    }

    @Deprecated("onActivityResult reste le plus simple sans AndroidX")
    override fun onActivityResult(code: Int, result: Int, data: Intent?) {
        if (code != ASK_FILE) return super.onActivityResult(code, result, data)
        pendingFiles?.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(result, data))
        pendingFiles = null
    }

    // Bouton PTT physique (téléphone durci, kit piéton) : il agit comme la barre d'espace de la console.
    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (event.keyCode in PTT_KEYS && web != null) {
            if (event.action == KeyEvent.ACTION_DOWN && event.repeatCount == 0) ptt(true)
            if (event.action == KeyEvent.ACTION_UP) ptt(false)
            return true
        }
        return super.dispatchKeyEvent(event)
    }

    /** Diffusion des touches des radios Hytera (même format que sur la PNC360S). */
    private val hyteraKeys = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            if (intent.getIntExtra("keycode", -1) == HYTERA_PTT) ptt(intent.getIntExtra("action", 1) == 0)
        }
    }

    private fun ptt(down: Boolean) {
        if (down == pttDown) return
        pttDown = down
        val type = if (down) "keydown" else "keyup"
        web?.evaluateJavascript("dispatchEvent(new KeyboardEvent('$type', { code: 'Space', key: ' ' }))", null)
    }

    @SuppressLint("UnspecifiedRegisterReceiverFlag") // avant Android 13 le drapeau n'existe pas ; la permission protège la diffusion
    override fun onResume() {
        super.onResume()
        visible = true
        val filter = IntentFilter("key.intent.action.onkeyevent")
        if (Build.VERSION.SDK_INT >= 33) registerReceiver(hyteraKeys, filter, "android.permission.INJECT_EVENTS", null, RECEIVER_EXPORTED)
        else registerReceiver(hyteraKeys, filter, "android.permission.INJECT_EVENTS", null)
        web?.onResume()
        listen()
    }

    override fun onPause() {
        visible = false
        unregisterReceiver(hyteraKeys)
        ptt(false)
        CookieManager.getInstance().flush() // la veille lit le cookie de connexion
        if (web != null) WatchService.start(this, WatchService.CHECK) // un SOS déjà en cours sonne dès qu'on quitte la console
        listen()
        super.onPause()
    }

    @Deprecated("Retour arrière simple, sans AndroidX")
    override fun onBackPressed() {
        val v = web ?: return leave()
        // Une fenêtre ou le panneau d'une radio est ouvert : Retour le ferme, comme la touche Échap sur un ordinateur.
        v.evaluateJavascript("(() => { const d = [...document.querySelectorAll('dialog[open]')].pop(); d?.dispatchEvent(new Event('cancel', { cancelable: true })); return !!d })()") { closed ->
            if (closed != "true") { if (v.canGoBack()) v.goBack() else leave() }
        }
    }

    private fun leave() { moveTaskToBack(true) } // la veille continue

    override fun onDestroy() {
        web?.destroy()
        web = null
        listen() // la console fermée n'écoute plus rien
        super.onDestroy()
    }

    companion object {
        private const val ASK_MIC = 1
        private const val ASK_FILE = 2
        private const val ASK_NOTIFY = 3
        private const val HYTERA_PTT = 142
        private val PTT_KEYS = setOf(HYTERA_PTT, KeyEvent.KEYCODE_HEADSETHOOK)

        /** La console est à l'écran : elle sonne elle-même, la veille ne notifie pas en double. */
        @Volatile var visible = false
    }
}
