# Histórico de versões

## 0.11.0

Versão de teste, ainda sem assinatura digital. Windows 10 ou 11 de 64 bits, com conta de administrador.

**Instalar ou atualizar**

- Baixe `Axion-0.11.0-setup.exe` (ou o ZIP portátil `Axion-0.11.0-win64.zip`) e confira o SHA-256 com o `SHA256SUMS.txt` desta página (PowerShell: `Get-FileHash .\Axion-0.11.0-setup.exe`).
- Vindo da 0.10.x ou da 0.9.1: instale por cima. O histórico em `C:\ProgramData\Axion` continua valendo, e o que já foi aplicado ainda pode ser desfeito.
- Desinstalar não desfaz os ajustes. Para voltar ao que era, use **Histórico › Desfazer tudo** antes de desinstalar.

**O que mudou**

- **Plano para este PC (motor adaptativo):** nova aba **Otimizar › Plano para este PC** (`#/plano`) que analisa a anatomia real de cada PC ou notebook (forma, CPU/X3D, GPU dedicada/integrada/híbrida Optimus, RAM e pressão ao vivo, SSD/HDD e espaço livre, térmica, monitor, rede, domínio/MDM, anti-cheats e jogos instalados) e gera um plano dinâmico cruzando **máquina × gargalos × perfil ativo × objetivo escolhido** (`Equilibrado`, `Máxima resposta e fluidez`, `Silêncio, temperatura e bateria` ou `Estabilidade, limpeza e correções`), com proteções explícitas, ações guiadas fora do Registro e roteiro de verificação.
- **Reconhecimento automático de hardware e sugestão de perfil:** na primeira abertura, uma coleta rápida isolada em processo filho classifica a máquina antes da escolha manual e sugere o perfil inicial coerente (ex.: Trabalho em notebook modesto com vídeo integrado e pouca RAM).
- **Inteligência para pouca RAM (`<= 8 GB`) e hardware modesto:** diagnósticos dedicados fora de jogos para Trabalho e Programação, justificativas sensíveis a pouca RAM e novo ajuste opcional **Desativar efeitos de transparência do Windows** (`ui.transparency.off`, gravando `EnableTransparency=0` com desfazer exato e pedido de sair e entrar na conta).
- **Notebook completo (bateria vs. tomada + Modern Standby):** detecção nativa de Modern Standby (`GetPwrCapabilities`), controle separado do modo de energia na bateria (`power.mode.battery.balanced` mantendo o modo da tomada intacto) e alerta quando o notebook usa plano de alto consumo.
- **Profundidade em Trabalho, Programação e iGPU:** medição real do tempo de inicialização (Visualizador de Eventos, ID 100) na Avaliação completa para perfis fora de jogo, diagnósticos de WSL/virtualização com pouca RAM, orientação informativa sobre Dev Drive (ReFS) no Windows 11 23H2+ e regras dedicadas para GPUs integradas Intel e AMD.
- **Honestidade de leitura, layout e desempenho:** qualquer otimização com leitura falha (`status == "error"`) fica fora dos planos e do 1 clique; Horário Ativo com falha de política passa a não lido (sem `-1:00`); eliminadas 3 consultas WMI duplicadas por análise; chips de hardware quebram linha sem corte em `1280×720`; e endurecimento de log, limpeza de arquivos, TXID DNS e timeout no servidor de preview.

**Testado só no simulador:** todas as novidades da 0.11.0 (Plano para este PC, sugestão automática de perfil, regras de pouca RAM e transparência, modo na bateria/Modern Standby, medição de boot e diagnósticos de Programação/iGPU) passam nos testes sobre o PC simulado (`mocksys`), ainda sem validação em hardware real. A 0.10.0 foi testada num notebook real com Windows 10.

O detalhe de cada mudança está no [`build/LEIA-ME.txt`](build/LEIA-ME.txt), que também vai dentro do pacote.

## 0.10.1

Versão de teste, ainda sem assinatura digital. Windows 10 ou 11 de 64 bits, com conta de administrador.

**Instalar ou atualizar**

- Baixe `Axion-0.10.1-setup.exe` (ou o ZIP portátil `Axion-0.10.1-win64.zip`) e confira o SHA-256 com o `SHA256SUMS.txt` desta página (PowerShell: `Get-FileHash .\Axion-0.10.1-setup.exe`).
- Vindo da 0.10.0 ou da 0.9.1: instale por cima. O histórico em `C:\ProgramData\Axion` continua valendo, e o que já foi aplicado ainda pode ser desfeito.
- Desinstalar não desfaz os ajustes. Para voltar ao que era, use **Histórico › Desfazer tudo** antes de desinstalar.

**O que mudou**

- **Modo Simples e modo Avançado:** a barra superior tem sempre o seletor. O Simples é uma tela só: a nota, o que mais pesa, "Aplicar recomendadas" (só itens sem risco, com a lista para conferir) e "Desfazer mudanças", sem sair dele. O Avançado é a interface completa. Instalação nova começa no Simples; quem já usava continua onde estava.
- **Ajuda "?" no lugar de parede de texto:** as explicações longas viraram uma frase na tela e um "?" que abre o resto logo abaixo. Nada foi removido.
- **Quatro estados no diagnóstico:** cada ponto diz se é "Problema confirmado", "Possível problema", "Informação insuficiente" ou "Condição normal". A nota de cada área fica neutra quando uma leitura de que ela depende não respondeu.
- **Otimizações mais claras:** cada item mostra o estado, o risco (também "seguro"), se foi o Axion que aplicou e, nesse caso, um "Desfazer" ali mesmo.
- **Cores da marca e contraste:** a paleta vem do azul e do laranja do logotipo, com contraste AA nos textos e botões.
- **PC que não é de jogo:** nos perfis Trabalho, Criação e Programação, o Início sugere a Avaliação completa no lugar de "Medir FPS", a busca não oferece o perfil do CS2 e "Jogos e medição" vai para o fim do menu.
- **Seleção em arquivo:** "Exportar seleção" salva a lista do que o Axion aplicou; "Importar seleção" abre o plano para você conferir, sem aplicar nada sozinho.
- **PC de empresa ou escola:** o Axion lê se o PC está num domínio ou num gerenciamento (MDM). Nesse caso, ou se não der para saber, "Desbloquear o Windows Update" sai do 1 clique e o diagnóstico manda falar com o TI.
- **Recurso do Windows com reinício pendente:** desligar um recurso opcional que pede reinício não é mais desfeito logo depois de aplicar.
- **Textos corrigidos:** a janela própria não é apresentada como proteção contra os outros programas da conta (o WebView2 roda sem privilégio); o aviso do modo navegador não manda instalar o WebView2 quando ele já está instalado; o diagnóstico mostra o nome das otimizações, nunca o código interno.

**Testado só no simulador:** o modo Simples/Avançado, a ajuda "?", a seleção em arquivo, a leitura de domínio e MDM e o recurso com reinício pendente. A 0.10.0 foi testada num notebook real com Windows 10 (instalar, analisar, aplicar, desfazer, desinstalar); ainda não num PC de jogo com placa de vídeo dedicada.

O detalhe de cada mudança está no [`build/LEIA-ME.txt`](build/LEIA-ME.txt), que também vai dentro do pacote.

## 0.10.0

Versão de teste, ainda sem assinatura digital. Windows 10 ou 11 de 64 bits, com conta de administrador.

**Instalar ou atualizar**

- Baixe o instalador `Axion-0.10.0-setup.exe` ou, se preferir não instalar nada, o ZIP portátil `Axion-0.10.0-win64.zip`. Os dois têm os mesmos arquivos.
- Antes de abrir, confira o SHA-256 do arquivo com o `SHA256SUMS.txt` desta página (PowerShell: `Get-FileHash .\Axion-0.10.0-setup.exe`). Sem assinatura, o Windows pode mostrar "O Windows protegeu o computador": depois de conferir, "Mais informações" › "Executar assim mesmo".
- Vindo da 0.9.1 (ZIP): feche o Axion e instale a 0.10.0 (ou extraia o ZIP novo). O histórico em `C:\ProgramData\Axion` continua valendo, então o que já foi aplicado ainda pode ser desfeito. Depois, a pasta do ZIP antigo e a pasta `%LOCALAPPDATA%\Axion\WebView2` (perfil antigo da janela) podem ser apagadas.
- Desinstalar não desfaz os ajustes. Para voltar ao que era, use **Histórico › Desfazer tudo** antes de desinstalar.

**O que mudou**

- **Instalador:** menu Iniciar, Configurações › Aplicativos, aviso quando falta o WebView2 Runtime. Na desinstalação, ele diz quantos ajustes do Axion ainda estão ativos e pergunta antes de apagar a pasta de dados (o padrão é manter).
- **"Não lido" no lugar de estado falso:** quando o Windows não responde a uma leitura, a tela diz "não lido" em tom neutro, a nota não aparece como "Excelente" e o Axion não aplica o ajuste que dependia dela (DNS, hibernação, recursos opcionais).
- **Desfazer por conta do Windows:** o que mudou no perfil de uma conta (mouse, acessibilidade, opções por jogo) só é desfeito por ela. Cancelar não interrompe um ajuste pela metade.
- **Frequência do monitor:** a nova taxa só fica gravada depois de "Manter"; sem resposta em 15 segundos, a tela volta sozinha à anterior.
- **Fontes revistas:** onde nenhuma fonte aberta confirma o texto, a evidência passou a baixa e a frase saiu. O SysMain em disco rígido e a volta do PowerThrottlingOff ao padrão saíram do 1 clique. A energia USB de mouse e teclado agora tem risco moderado, e o V-Sync forçado no driver NVIDIA deixou de vir marcado.
- **Interface:** o Modo simples ganhou "Desfazer mudanças" e "Sair do modo simples", os perfis Trabalho, Criação e Programação não destacam mais o CS2, e aparece um aviso quando a medição é feita na bateria.
- **Proteção:** a pasta de dados (histórico para desfazer, chave dos registros) fica onde só administradores alteram. O perfil da janela continua na pasta da sua conta, porque o WebView2 abre a página sem privilégio de administrador.

**Testado só no simulador:** a confirmação de 15 s da frequência do monitor (não num monitor real), a medição de FPS, o relatório da partida, o preset do CS2 e o perfil do driver NVIDIA (não há jogo, placa de vídeo dedicada nem anti-cheat reais no ambiente de teste). O instalador foi testado num Windows limpo da nuvem, instalando e desinstalando sem telas, e num notebook real com Windows 10 (instalar, analisar, aplicar, desfazer um item e tudo, desinstalar); ainda não num PC de jogo com placa de vídeo dedicada.

O detalhe de cada mudança, com o porquê, está no [`build/LEIA-ME.txt`](build/LEIA-ME.txt), que também vai dentro do pacote.

## 0.9.1

- **Interface nova:**
  - menu com sete entradas: Início, Otimizar, Diagnóstico, Jogos, Medir, Manutenção e Sobre;
  - busca Ctrl+K para qualquer página, ação ou otimização;
  - Início com a nota, o botão "Aplicar as recomendadas" e o ciclo analisar → aplicar → medir.
- **Aviso térmico do processador**, só com o que o Windows documenta e expõe sem driver:
  - desligamento por temperatura crítica;
  - throttling térmico confirmado pelo Windows;
  - limite do firmware;
  - zonas térmicas e limite de frequência por temperatura, também amostrados durante as medições de FPS e as partidas.
- **Ícone do programa** com a marca oficial. Os recursos do executável (ícone, manifesto e versão) passam a ser gerados por `cmd/axion-rsrc`.
- **Notebook:**
  - menos falsos alarmes: tela a 60 Hz na bateria, memória soldada, desligamento depois de tela azul;
  - "Modo de energia" com desfazer que espera o carregador.
- **Segurança:**
  - variáveis de ambiente que redirecionam código são limpas;
  - desinstaladores de pastas sem proteção rodam sem administrador;
  - a quarentena recusa junções;
  - o winget só é usado a partir da pasta protegida do pacote.
- **Licença MIT.**

## 0.9.0

- **Saúde do Windows:** telas azuis com orientação por código, drivers vulneráveis, reparo com DISM e SFC.
- **Prova no seu PC:** mede um ajuste antes e depois e só o mantém se houver melhora comprovada.
- **Perfil do driver NVIDIA:** leitura e correção com desfazer exato.
- **Relatório da partida** e **preset competitivo do CS2**.
- **Desfazer exato:** inicialização e DNS também passam a ter.
