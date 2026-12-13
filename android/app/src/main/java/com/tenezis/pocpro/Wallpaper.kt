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
            WallpaperManager.getInstance(context).setBitmap(draw(context))
            done.edit().putInt("version", VERSION).apply()
        } catch (e: IOException) {
            Log.e(TAG, "fond d'écran non posé", e)
        }
    }

    private fun draw(context: Context): Bitmap {
        val screen = DisplayMetrics()
        @Suppress("DEPRECATION") // le remplaçant demande Android 11
        context.getSystemService(WindowManager::class.java).defaultDisplay.getRealMetrics(screen)
        val w = screen.widthPixels
        val h = screen.heightPixels
        val bitmap = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        canvas.drawColor(context.getColor(R.color.wallpaper))

        val size = minOf(w, h) / 2
        val left = (w - size) / 2
        val top = h / 8
        context.getDrawable(R.drawable.ic_launcher)?.run {
            setBounds(left, top, left + size, top + size)
            draw(canvas)
        }
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = context.getColor(android.R.color.white)
            textAlign = Paint.Align.CENTER
            textSize = size * 0.32f
            isFakeBoldText = true
        }
        canvas.drawText(context.getString(R.string.app_name), w / 2f, top + size * 1.42f, paint)
        return bitmap
    }
}
