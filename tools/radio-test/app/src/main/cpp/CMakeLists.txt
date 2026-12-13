cmake_minimum_required(VERSION 3.22.1)
project(voicecodec C)

# Opus est téléchargé à la première compilation ; l'empreinte garantit le contenu.
include(FetchContent)
set(BUILD_SHARED_LIBS OFF)
set(OPUS_BUILD_TESTING OFF)
set(OPUS_BUILD_PROGRAMS OFF)
FetchContent_Declare(opus
    URL https://downloads.xiph.org/releases/opus/opus-1.6.1.tar.gz
    URL_HASH SHA256=6ffcb593207be92584df15b32466ed64bbec99109f007c82205f0194572411a1)
FetchContent_MakeAvailable(opus)

add_library(voicecodec SHARED opus_jni.c)
target_link_libraries(voicecodec opus)
