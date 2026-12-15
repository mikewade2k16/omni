import { ref } from 'vue'

// Pulso do omnichannel: o socket do inbox (que fica montado na pagina) avisa aqui cada vez que
// chega mensagem, conversa ou invalidacao. Telas irmas (quadro do funil) observam o contador e
// releem as proprias leituras autorizadas, sem abrir outro socket e sem receber dado do evento.
const pulse = ref(0)

export function bumpOmnichannelPulse(): void {
  pulse.value += 1
}

export function useOmnichannelPulse() {
  return pulse
}
