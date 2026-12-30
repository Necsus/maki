# WI-105 — Afficher la réflexion du modèle dans le TUI

## Objectif

En plein écran, voir la réflexion diffusée par le modèle avant ou pendant sa réponse, dans un bloc distinct du texte final. Aujourd’hui chaque adaptateur écarte la réflexion (`chatcompletions.textDelta`, `copilot/messageState.blockText`, `responses.ReadStream`) et seul le texte visible atteint l’interface, ce qui empêche d’observer cette partie de ce que le modèle produit.

## Périmètre

Après le WI-092. Transporter la réflexion diffusée jusqu’au TUI et l’afficher dans un bloc distinct, séparé de la réponse, pour les protocoles déjà pris en charge par Maki :

- **Chat Completions** : `reasoning_content` et blocs typés `thinking` (llama.cpp, Copilot en Chat Completions).
- **Messages** : blocs `thinking` et deltas `thinking_delta` (Copilot).
- **Responses** : événements textuels de réflexion, lorsque le fournisseur en diffuse (Ollama, oMLX, Ollama Cloud, OpenAI, OpenCode, Copilot).

La réflexion n’est affichée que si le fournisseur en envoie. Mettre à jour le guide, dont la phrase « la réflexion n’est pas recopiée » pour llama.cpp, ainsi que le README s’il décrit l’affichage.

Exclus : le mode texte interactif et les entrées redirigées, le harnais Antigravity, les sous-agents, le compactage, Gemini et les fournisseurs non encore implémentés, la persistance de la réflexion, son ajout au contexte, son export dans le JSON du WI-104, un réglage de visibilité ou un nouveau niveau d’effort, un compteur dédié.

**À trancher avec l’auteur avant l’implémentation :**

1. **Durée d’affichage** : conserver le bloc dans l’échange jusqu’à `/clear` ou jusqu’au changement de session (proposition), ou l’effacer dès que la réponse ou la fin de tour arrive ?
2. **Contenu Responses** : n’afficher que le résumé (`response.reasoning_summary_text.delta`), ou le texte brut (`response.reasoning_text.delta`), ou le résumé lorsqu’il existe et le texte brut sinon. Proposition : afficher le résumé s’il est émis, sinon le texte brut, sans mélanger les deux flux.
3. **Présentation** : pas de titre ; la réflexion est affichée en gris au-dessus de la réponse, et encadrée par deux lignes fines lorsque les couleurs sont désactivées (`NO_COLOR`).

## Contraintes

- **Séparation stricte entre réflexion et réponse.** La réflexion ne rejoint jamais le texte de réponse ni l’historique : pas de concaténation dans les messages, pas de réenvoi au tour suivant, aucune présence dans `/context`, dans l’export du contexte ou dans la détection d’appels d’outils. La fin de tour garde ses critères actuels : une réponse sans texte visible ni outil reste en échec.
- **Mesures inchangées.** Les tokens de réflexion sont déjà comptés dans les tokens de sortie déclarés par le fournisseur. Aucun double comptage, aucun nouveau compteur dans `/stats` ni `/cost`.
- **Traces et erreurs.** La réflexion ne doit apparaître ni dans les traces `-debug`, ni dans les messages d’erreur, ni dans les notifications : conserver le filtrage actuel, y compris quand une erreur brute ou un `-debug` actif contient ce texte. Le texte de réponse reste tracé comme aujourd’hui.
- **Contenu non fiable.** La réflexion est échappée comme le texte affiché (séquences de contrôle neutralisées), jamais interprétée ni exécutée. Elle reste distincte de la réponse par son style en couleur et par deux lignes fines avec `NO_COLOR`, y compris en largeur étroite.
- **Flux progressif.** Les fragments s’affichent au fil de l’eau, sans mise en tampon de la réponse ni requête supplémentaire. Un flux de réflexion démesuré ne doit pas bloquer la réponse ni consommer une mémoire sans limite ; en cas de troncature de l’affichage, le signaler visiblement et le tester.
- **Annulation et échec.** `Échap`, une erreur d’écriture, une coupure ou une fin `response.completed` absente suivent les règles actuelles : le tour incomplet n’entre pas dans la conversation et rien de la réflexion n’est réinjecté. `/clear` retire aussi les réflexions affichées.
- **Blocs opaques ignorés.** `redacted_thinking` et les contenus chiffrés ou non textuels restent hors affichage, sans échec du tour.
- **Périmètre des changements.** Aucun nouvel appel réseau, aucune modification du prompt envoyé, des permissions, du choix de modèle ou du niveau d’effort. Adapter les tests existants qui vérifient l’absence de réflexion dans le texte visible et dans les traces, sans affaiblir ces garanties.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests), `go test ./...`, avec flux et terminal simulés, sans serveur ni clé réelle.

Vérifier pour chaque protocole les fragments de réflexion avant et entre les fragments de texte, l’absence de réflexion (comportement actuel inchangé), `redacted_thinking`, le choix résumé/texte brut des Responses selon l’arbitrage, et l’absence de doublon entre les deux. Vérifier que le texte de réponse écrit sur le flux reste seul, que le contexte, `/context`, l’export et la requête suivante ne contiennent pas la réflexion, et que les mesures ne changent pas. Vérifier qu’aucun contenu de réflexion n’apparaît dans une trace `-debug`, une erreur ou une notification, y compris avec une erreur brute le contenant. Vérifier l’échappement des séquences de contrôle, la largeur étroite, `NO_COLOR`, l’annulation `Échap` pendant la réflexion, l’erreur d’écriture, un flux de réflexion démesuré et un tour limité à la réflexion sans texte visible.

## Acceptation fonctionnelle — Auteur de Maki

- Avec un modèle qui diffuse une réflexion (par exemple llama.cpp ou Ollama avec réflexion activée, ou un modèle distant qui expose un résumé), envoyer une question : la réflexion apparaît progressivement dans un bloc distinct, puis la réponse s’affiche séparément.
- Ouvrir `/context` après ce tour : la réflexion n’y figure pas. Poser une nouvelle question : le prochain envoi ne la contient pas et elle ne réapparaît pas dans la réponse.
- Interrompre avec `Échap` pendant la réflexion : l’affichage cesse et aucun tour incomplet n’entre dans la conversation. `/clear` efface aussi les réflexions affichées.
- Avec un modèle qui n’envoie pas de réflexion : l’affichage reste inchangé.
- Relancer avec `NO_COLOR=1` et réduire la largeur du terminal : la réflexion reste lisible et distincte de la réponse.
- Lancer avec `-debug` sur un tour contenant une réflexion : le texte de la réflexion n’apparaît pas dans les traces.
