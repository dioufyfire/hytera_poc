package com.tenezis.pocpro

import android.app.WallpaperManager
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Paint
import android.util.DisplayMetrics
import android.util.Log
import android.view.WindowManager
import java.io.IOException

/** Fond d'écran de la radio : le logo et le nom de l'app. */
object Wallpaper {
    /** À augmenter après un changement de logo, pour remplacer le fond des radios déjà installées. */
    private const val VERSION = 1

    /** Pose le fond d'écran une seule fois par version, pour respecter un choix fait ensuite sur la radio. */
    fun apply(context: Context) {
        val done = context.getSharedPreferences("wallpaper", Context.MODE_PRIVATE)
        if (done.getInt("version", 0) == VERSION) return
        try {
            val manager = WallpaperManager.getInstance(context)
            manager.setBitmap(draw(context, manager))
            done.edit().putInt("version", VERSION).apply()
        } catch (e: IOException) {
            Log.e(TAG, "fond d'écran non posé", e)
        }
    }

    private fun draw(context: Context, manager: WallpaperManager): Bitmap {
        val screen = DisplayMetrics()
        @Suppress("DEPRECATION") // le remplaçant demande Android 11
        context.getSystemService(WindowManager::class.java).defaultDisplay.getRealMetrics(screen)
        val w = screen.widthPixels
        val h = screen.heightPixels
        // À la taille demandée par l'accueil, sinon Android agrandit l'image. Il en montre ensuite le milieu.
        val bitmap = Bitmap.createBitmap(
            maxOf(w, manager.desiredMinimumWidth), maxOf(h, manager.desiredMinimumHeight), Bitmap.Config.ARGB_8888,
        )
        val canvas = Canvas(bitmap)
        canvas.drawColor(context.getColor(R.color.wallpaper))
        canvas.translate((bitmap.width - w) / 2f, (bitmap.height - h) / 2f)

        // Sur la PNC360S, l'accueil affiche une grande icône au centre : le logo se met à sa gauche.
        val wide = w > h
        val size = if (wide) w / 4 else w / 2
        val left = if (wide) w / 25 else (w - size) / 2
        val top = h * 3 / 10
        context.getDrawable(R.drawable.ic_launcher)?.run {
            setBounds(left, top, left + size, top + size)
            draw(canvas)
        }
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = context.getColor(android.R.color.white)
            textAlign = Paint.Align.CENTER
            textSize = size * 0.28f
            isFakeBoldText = true
        }
        canvas.drawText(context.getString(R.string.app_name), left + size / 2f, top + size * 1.34f, paint)
        return bitmap
    }
}
