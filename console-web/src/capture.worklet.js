// Regroupe le son du micro par blocs de 20 ms et l'envoie à la page.
class Capture extends AudioWorkletProcessor {
  block = new Float32Array(sampleRate / 50)
  used = 0

  process([input]) {
    const samples = input[0]
    if (!samples) return true
    for (const x of samples) {
      this.block[this.used++] = x
      if (this.used === this.block.length) {
        this.port.postMessage(this.block)
        this.used = 0
      }
    }
    return true
  }
}

registerProcessor('capture', Capture)
