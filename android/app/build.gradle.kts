// AGP 9 compile Kotlin sans plugin supplémentaire.
plugins { id("com.android.application") version "9.1.0" }

android {
    namespace = "com.tenezis.pocpro"
    compileSdk = 36
    ndkVersion = "28.2.13676358"
    defaultConfig {
        applicationId = "com.tenezis.pocpro"
        minSdk = 24
        targetSdk = 24 // radios sous Android 7 et 8, installation par ADB
        versionCode = 1
        versionName = "0.1"
        ndk { abiFilters += "armeabi-v7a" } // la PNC360S est en 32 bits uniquement
        externalNativeBuild { cmake { arguments += "-DCMAKE_BUILD_TYPE=Release" } }
    }
    externalNativeBuild {
        cmake {
            path = file("src/main/cpp/CMakeLists.txt")
            version = "3.22.1"
        }
    }
    lint { disable += "ExpiredTargetSdkVersion" } // pas de publication sur le Play Store
}

dependencies {
    implementation("com.squareup.okhttp3:okhttp:4.12.0") // la version 5 demande une compilation avec Android 37
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250517") // Android fournit org.json, pas la JVM des tests
}
