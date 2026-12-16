plugins { id("com.android.application") }

// Nombre de commits, comme l'app des radios : augmente à chaque modification.
val build = providers.exec { commandLine("git", "rev-list", "--count", "HEAD"); isIgnoreExitValue = true }
    .standardOutput.asText.get().trim().toIntOrNull() ?: 1

android {
    namespace = "com.tenezis.superviseur"
    compileSdk = 36
    defaultConfig {
        applicationId = "com.tenezis.superviseur"
        minSdk = 26 // téléphones Android 8 et plus
        targetSdk = 35
        versionCode = build
        versionName = "0.1.$build"
    }
}

dependencies {
    implementation("com.squareup.okhttp3:okhttp:4.12.0") // veille des alarmes, écran éteint
}
