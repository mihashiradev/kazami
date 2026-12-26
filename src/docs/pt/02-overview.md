---
title: Visão geral
description: A página inicial: três vistas e como compor um conjunto próprio de widgets.
---

A **Visão geral** é a primeira página depois de iniciar sessão. Responde a uma pergunta — «está tudo bem agora?» — e leva diretamente ao sítio onde está o problema.

## Três vistas

A vista escolhe-se em **Definições → Geral → Visão geral**. É uma definição pessoal: cada utilizador tem a sua. Quem não tem acesso às definições da organização encontra a mesma escolha no perfil.

| Vista | Para que serve |
| --- | --- |
| **Clássica** | Gráficos dos hosts no período escolhido, alertas, contentores, canais de notificação e origens. |
| **Simples** | O estado do sistema num só ecrã: o que falhou, onde faltam recursos, que hosts têm problemas. Serve tanto a programadores como a quem está de piquete. |
| **Personalizada** | Um conjunto próprio de widgets: as métricas, os hosts, os projetos, os logs, as ligações e as notas que fizerem falta. |

![Visão geral simples: estado, problemas, recursos e hosts](overview.jpg)

## Vista simples

No topo está a linha de estado: **Tudo a funcionar**, **A funcionar com avisos** ou **Há falhas**. Ao lado ficam os contadores de hosts, contentores, alertas e erros nos logs na última hora — cada um abre a respetiva secção.

- **Requer atenção** — alertas disparados, contentores que falharam, canais que não entregam e origens sem projeto. O mais urgente vem primeiro.
- **Recursos** — para a CPU, a memória, o disco e o load average, mostra o host mais ocupado e quantos outros estão acima do limiar. O load average é calculado em relação ao número de núcleos, por isso é possível comparar máquinas de tamanhos diferentes.
- **Hosts** — uma tabela que começa pelos hosts com problemas e pelas máquinas mais ocupadas.

> **Dica.** O Kazami nunca calcula a média entre hosts: uma média esconde o problema. É sempre mostrada a máquina concreta.

## Vista personalizada

1. Escolha a vista **Personalizada** e clique em **Personalizar** no topo da página.
2. **Adicionar widget** abre o catálogo: uma métrica como número ou gráfico, os hosts mais ocupados, um mapa de hosts, um host ou um projeto, erros nos logs, ligações, uma nota.
3. No modo de edição, cada widget tem um tamanho (S, M, L, XL), setas para mudar a ordem, definições e um botão para o remover. Também é possível arrastar os widgets pela pega.
4. Cada alteração é guardada de imediato e a mesma vista aparece noutro computador. **Concluído** fecha o modo de edição.

Um widget foi removido por engano? Em baixo aparece um botão para anular. **Repor** traz de volta o conjunto predefinido.
