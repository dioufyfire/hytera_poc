package com.tenezis.pocpro

import kotlin.math.sqrt

/**
 * Raccourcit un son de 15 à 30 ms sans changer la hauteur de la voix, pour rattraper un retard.
 *
 * Retire un morceau du son en choisissant sa longueur pour que les deux bords se ressemblent, puis les
 * fond l'un dans l'autre. Modifie [pcm] sur place et renvoie le nouveau nombre d'échantillons.
 */
fun shorten(pcm: ShortArray, samples: Int): Int {
    if (samples < MAX_CUT + JOIN) return samples
    var cut = MAX_CUT
    var best = Double.NEGATIVE_INFINITY
    for (candidate in MAX_CUT downTo MIN_CUT step STEP) { // à égalité, dans un silence, la plus longue
        var product = 0.0
        var energy = 1.0 // évite une division par zéro dans le silence
        for (i in 0 until JOIN step STEP) {
            val b = pcm[candidate + i].toDouble()
            product += pcm[i] * b
            energy += b * b
        }
        val likeness = product / sqrt(energy)
        if (likeness > best) {
            best = likeness
            cut = candidate
        }
    }
    for (i in 0 until JOIN) pcm[i] = ((pcm[i] * (JOIN - i) + pcm[cut + i] * i) / JOIN).toShort()
    pcm.copyInto(pcm, JOIN, cut + JOIN, samples)
    return samples - cut
}

private const val MIN_CUT = PLAY_RATE * 15 / 1000
private const val MAX_CUT = PLAY_RATE * 30 / 1000 // la différence couvre une période des voix graves
private const val JOIN = PLAY_RATE / 100
private const val STEP = 4 // précision suffisante, et calcul léger pour la radio
