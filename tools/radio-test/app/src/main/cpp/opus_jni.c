// Pont minimal entre OpusCodec.kt et libopus. Mono, trames de 60 ms.
#include <jni.h>
#include <opus.h>

#define MAX_PACKET 400
#define MAX_SAMPLES 2880 // 60 ms à 48 kHz

JNIEXPORT jlong JNICALL
Java_com_tenezis_radiotest_OpusEncoder_create(JNIEnv *env, jobject self, jint rate, jint bitrate) {
    int err;
    OpusEncoder *enc = opus_encoder_create(rate, 1, OPUS_APPLICATION_VOIP, &err);
    if (err != OPUS_OK) return 0;
    opus_encoder_ctl(enc, OPUS_SET_BITRATE(bitrate));
    opus_encoder_ctl(enc, OPUS_SET_COMPLEXITY(5));
    opus_encoder_ctl(enc, OPUS_SET_SIGNAL(OPUS_SIGNAL_VOICE));
    opus_encoder_ctl(enc, OPUS_SET_INBAND_FEC(1));
    opus_encoder_ctl(enc, OPUS_SET_PACKET_LOSS_PERC(5));
    return (jlong) (intptr_t) enc;
}

JNIEXPORT jbyteArray JNICALL
Java_com_tenezis_radiotest_OpusEncoder_encode(JNIEnv *env, jobject self, jlong handle, jshortArray pcm) {
    unsigned char out[MAX_PACKET];
    jsize samples = (*env)->GetArrayLength(env, pcm);
    jshort *in = (*env)->GetShortArrayElements(env, pcm, NULL);
    if (!in) return NULL;
    int n = opus_encode((OpusEncoder *) (intptr_t) handle, in, samples, out, MAX_PACKET);
    (*env)->ReleaseShortArrayElements(env, pcm, in, JNI_ABORT);
    if (n < 0) return NULL;
    jbyteArray result = (*env)->NewByteArray(env, n);
    if (result) (*env)->SetByteArrayRegion(env, result, 0, n, (jbyte *) out);
    return result;
}

JNIEXPORT void JNICALL
Java_com_tenezis_radiotest_OpusEncoder_destroy(JNIEnv *env, jobject self, jlong handle) {
    opus_encoder_destroy((OpusEncoder *) (intptr_t) handle);
}

JNIEXPORT jlong JNICALL
Java_com_tenezis_radiotest_OpusDecoder_create(JNIEnv *env, jobject self, jint rate) {
    int err;
    OpusDecoder *dec = opus_decoder_create(rate, 1, &err);
    return err == OPUS_OK ? (jlong) (intptr_t) dec : 0;
}

// packet == NULL : paquet perdu, Opus comble le trou.
JNIEXPORT jint JNICALL
Java_com_tenezis_radiotest_OpusDecoder_decode(JNIEnv *env, jobject self, jlong handle, jbyteArray packet, jshortArray out) {
    opus_int16 pcm[MAX_SAMPLES];
    unsigned char in[MAX_PACKET];
    jsize len = 0;
    if (packet) {
        len = (*env)->GetArrayLength(env, packet);
        if (len > MAX_PACKET) return OPUS_BAD_ARG;
        (*env)->GetByteArrayRegion(env, packet, 0, len, (jbyte *) in);
    }
    jsize room = (*env)->GetArrayLength(env, out);
    if (room > MAX_SAMPLES) room = MAX_SAMPLES;
    int n = opus_decode((OpusDecoder *) (intptr_t) handle, packet ? in : NULL, len, pcm, room, 0);
    if (n > 0) (*env)->SetShortArrayRegion(env, out, 0, n, pcm);
    return n;
}

JNIEXPORT void JNICALL
Java_com_tenezis_radiotest_OpusDecoder_destroy(JNIEnv *env, jobject self, jlong handle) {
    opus_decoder_destroy((OpusDecoder *) (intptr_t) handle);
}
