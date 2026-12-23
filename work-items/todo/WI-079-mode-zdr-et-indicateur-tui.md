# WI-079 — Mode ZDR par défaut si disponible et indicateur cadenas dans le TUI

## Objectif

Activer automatiquement le mode ZDR (*Zero Data Retention*) lorsqu’un fournisseur le propose par requête, et afficher dans le TUI un petit cadenas coloré indiquant à tout moment ce que Maki sait réellement du statut ZDR du modèle actif. L’utilisateur voit d’un coup d’œil si le ZDR est confirmé actif (vert), incertain ou non vérifiable (gris), ou indisponible / désactivé (rouge), sans bloquer les appels.

## Périmètre

Inclus :

- Ajouter au contrat fournisseur/modèle la représentation du statut ZDR (`confirmé actif`, `incertain`, `indisponible`) et, pour les fournisseurs qui exposent un réglage ZDR par appel, une option cochée par défaut et basculable dans le TUI.
- Exploiter les signaux déjà présents dans les catalogues actuels sans requête réseau supplémentaire :
  - **OpenCode Go** : lire `go.zdr` dans le catalogue (`/inference/go/v1/models`) — `true` → vert, `false` → rouge, absent ou invalide → gris.
  - **OpenAI (ChatGPT), GitHub Copilot, OpenCode (à l’usage)** : statut `incertain` (gris) tant que l’API utilisée ne renvoie pas de garantie ZDR par modèle ou par requête.
- Afficher un petit cadenas coloré dans le bandeau au-dessus de la saisie en plein écran (à côté du modèle actif, sans ajouter de ligne), ainsi qu’un repère dans le sélecteur de modèles lorsque le catalogue renseigne le ZDR.
- Documenter la lecture des trois états et leurs limites dans `GUIDE.md`.

Exclu :

- Bloquer un envoi lorsque le ZDR est indisponible ou incertain (mode opportuniste : on active si disponible, sinon on informe).
- Ajouter une requête réseau dédiée à la vérification des politiques de rétention.
- Maintenir une table statique de politiques contractuelles déconnectée des réponses API.
- Modifier le mode texte ou les entrées redirigées.

**À trancher avec l’auteur avant l’implémentation :**

1. **Modèles locaux (`ollama`, `omlx`)** : afficher le cadenas en vert (aucun envoi distant) ou masquer le cadenas pour le local ?
2. **Symbole et `NO_COLOR`** : glyphe du cadenas (un emoji `🔒` peut occuper 2 colonnes selon le terminal ; un repère ASCII/Unicode de largeur stable évite les décalages) et marqueur lisible quand `NO_COLOR` neutralise les couleurs.
3. **Case à cocher dans le TUI** : aucun fournisseur actuel de Maki n’expose encore d’en-tête ou de paramètre ZDR par requête (`go.zdr` sur OpenCode Go est une propriété en lecture seule du modèle). Afficher la case uniquement pour les fournisseurs qui prennent en charge un réglage par requête (prête dans le contrat), ou ajouter dès maintenant une option dans le menu qui s’active dès qu’un fournisseur la déclare ?

## Contraintes

### Vérité du statut et activation

- **Vert (confirmé actif)** uniquement lorsque le fournisseur confirme explicitement le ZDR pour le modèle actif et que, le cas échéant, l’option ZDR est cochée. Ne jamais afficher le vert sur la seule base de `store: false`, qui ne garantit pas l’absence de rétention côté fournisseur.
- **Gris (incertain)** lorsque Maki ne dispose d’aucun signal vérifiable (champ absent ou invalide, fournisseur sans métadonnée ZDR, état non encore connu).
- **Rouge (indisponible ou désactivé)** lorsque le fournisseur déclare explicitement l’absence de ZDR (ex. `go.zdr: false`), ou lorsque l’utilisateur a décoché une option ZDR disponible.
- Lorsqu’un fournisseur prend en charge un paramètre ZDR par requête, l’option est **cochée par défaut** et transmise dans l’appel. Décocher l’option retire le paramètre et fait passer le cadenas en rouge. Aucun repli silencieux ne doit laisser le cadenas vert si le paramètre n’est pas envoyé.
- Si le ZDR est incertain ou indisponible, les envois restent autorisés sans blocage.

### Affichage TUI

```text
 ≈$0.05                                    [cadenas] GPT-5.4
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
 ❯
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
```

- Afficher le cadenas sur la ligne existante du bandeau au-dessus de la saisie, à côté du modèle actif, sans ajouter de ligne ni déplacer le coût estimé à gauche ou les compteurs du pied de page.
- Utiliser les styles existants (`green`, `gray`, `red`) et garantir que les trois états restent distinguables lorsque `NO_COLOR` est défini.
- En largeur réduite, éviter tout chevauchement ou débordement : le coût estimé reste masqué en priorité si la place manque, puis le nom du modèle est tronqué proprement.
- Mettre à jour l’indicateur immédiatement après chaque changement de fournisseur, de modèle ou d’option ZDR, sans déclencher de requête réseau supplémentaire.
- Lorsque le catalogue d’un fournisseur renseigne le ZDR par modèle (ex. OpenCode Go), afficher le statut correspondant sur chaque ligne du sélecteur `/model` afin d’éclairer le choix avant validation.

### Confidentialité et traces

- Ne rien journaliser de sensible et préserver le filtrage actuel de `-debug`. Lorsqu’un fournisseur envoie un champ ZDR dans le corps JSON d’une requête, il reste observable dans `-debug` comme le reste de la charge utile.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) (`go test ./...`) avec fournisseurs simulés, sans serveur réel ni accès réseau :

- Vérifier le décodage de `go.zdr` pour OpenCode Go : `true` → actif confirmé, `false` → indisponible, champ absent ou non booléen → incertain.
- Vérifier que les fournisseurs distants sans signal API (`openai`, `copilot`, `opencode`) renvoient le statut incertain malgré `store: false`, et vérifier le comportement retenu pour `ollama` et `omlx`.
- Simuler un fournisseur supportant une option ZDR par requête : activée par défaut (paramètre transmis, cadenas vert), puis décochée par l’utilisateur (paramètre absent, cadenas rouge).
- Vérifier le rendu du bandeau en plein écran pour les trois états (vert, gris, rouge), avec `NO_COLOR`, en largeur réduite avec coût affiché, ainsi que la mise à jour immédiate lors d’un changement de modèle ou de fournisseur et l’absence de requête réseau supplémentaire.

## Acceptation fonctionnelle — Auteur de Maki

- Ouvrir Maki en plein écran sur un fournisseur distant sans signal ZDR vérifiable (ex. OpenAI, Copilot ou OpenCode à l’usage) : le cadenas apparaît en gris près du modèle actif, sans ligne supplémentaire ni chevauchement avec le coût estimé.
- Passer sur OpenCode Go et ouvrir `/model` : distinguer dans la liste les modèles ZDR confirmés et ceux sans ZDR ; sélectionner un modèle `go.zdr: true` affiche le cadenas en vert, puis sélectionner un modèle `go.zdr: false` le fait passer immédiatement en rouge, tout en permettant l’envoi.
- Réduire la largeur du terminal : aucun chevauchement ni saut de ligne, le bandeau reste propre.
- Relancer avec `NO_COLOR=1` : les trois états restent distinguables sans couleur.
- Vérifier le comportement choisi pour un modèle local (`ollama` ou `omlx`) et, lorsqu’un fournisseur expose une option ZDR par appel, vérifier qu’elle est cochée par défaut et que son décochage passe le cadenas en rouge.
