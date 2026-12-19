// Pont avec l'app superviseur Android, qui affiche cette console : absent dans un navigateur.

type App = {
  /** Écoute en arrière-plan choisie par l'utilisateur, gardée par le téléphone. */
  backgroundListening(): boolean
  setBackgroundListening(on: boolean): void
  /** Une voix est ouverte (groupe, appel privé, annonce) : l'app sait s'il faut la garder hors de l'écran. */
  voice(on: boolean): void
}

/** Version de l'app superviseur qui affiche la console, d'après son navigateur. */
export const appVersion = /PocProSuperviseur\/([\w.]+)/.exec(navigator.userAgent)?.[1]

export const app = (window as unknown as { PocProApp?: App }).PocProApp
