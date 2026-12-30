# WI-102 — Présenter l’utilisation du contexte dans `/stats` et alléger `/context`

## Objectif

Suivre l’utilisation du contexte et la taille du prompt structuré dans `/stats`, afin que `/context` en plein écran serve uniquement à inspecter le contenu du prochain envoi sans mélanger contenu et mesures.

## Périmètre

Après le WI-050, ajouter dans la vue `/stats` du plein écran une section d’utilisation du contexte et de la session : occupation courante (déplacée de `/context`), pic d’occupation depuis le dernier `/clear`, fenêtre, pourcentage, reste ou dépassement estimé, dernière inférence (entrée, sortie, lecture et écriture de cache, entrée hors cache) et cumul de session (compactages inclus, même cycle de vie que `/cost`), avec les valeurs manquantes explicites. Le cumul par tour reste dans les bilans de tour du WI-050, sans double définition. Ajouter la taille en octets du prompt structuré par section (instructions, définitions d’outils, messages), sans convertir ces octets en tokens par segment.

En plein écran uniquement, déplacer dans `/stats` les mesures de tokens et d’occupation aujourd’hui présentées par `/context`. `/context` en plein écran conserve uniquement le contenu du prochain envoi : instruction de Maki, consignes `AGENTS.md`, définitions d’outils et messages (y compris les appels et résultats d’écriture retenus après un échec de réponse finale).

Séparer le rendu plein écran de `/context` du mode texte interactif (`contextCommand`) pour que le mode texte conserve son comportement actuel, y compris ses mesures dans `/context`. Les compteurs du bas du plein écran et Antigravity restent inchangés.

Mettre à jour le guide pour décrire la nouvelle répartition entre `/context` et `/stats`.

Exclure la grille d’invalidation du cache et les tailles encodées sur le fil, qui relèvent du WI-103, ainsi que la télémétrie distante, le journal sur disque et l’estimation d’un prix monétaire.

## Contraintes

- Définir de manière déterministe la taille en octets du prompt structuré (`agent.Prompt`, avant sérialisation propre à chaque protocole) et la libeller explicitement comme telle pour ne pas la confondre avec les octets encodés sur le fil du WI-103 :
  - `instructions` : octets UTF-8 de `Prompt.Instructions` (instruction Maki et consignes `AGENTS.md` actives) ;
  - `tools` : octets de l’encodage JSON canonique des `ToolDefinition` proposées (clés triées, `0` si aucun outil n’est proposé) ;
  - `messages` : somme des octets UTF-8 des champs textuels des messages du prochain envoi (`Content` pour les messages texte, et `Call.Name`, `Call.Arguments` et `Output` pour chaque échange d’outil).
- Extraire un helper partagé de normalisation des compteurs à partir de `internal/ui/session_cost.go` afin que `/cost`, `/stats` et la grille du WI-103 appliquent exactement les mêmes règles : `nil` signifie mesure absente (`—`), ne jamais assimiler une absence à zéro ni additionner deux fois les tokens en cache. Ne pas calculer un taux de cache trompeur lorsque le protocole rapporte un total `Input` susceptible d’omettre des compteurs non reçus (cas Messages). Traiter `CacheWrite` absent (par exemple sur Chat Completions) comme non rapporté (`—`), jamais comme zéro.
- Distinguer clairement l’occupation courante (fondée sur la dernière inférence du dernier tour réussi), le pic d’occupation depuis le dernier `/clear`, le cumul du tour (porté par les bilans du WI-050) et le cumul de session (porté par cette section, compactages compris).
- `/clear` efface l’occupation courante et le pic courant (en complément des bilans de tour du WI-050), sans effacer le cumul de session ni les requêtes déjà transmises, suivant le cycle de vie de `/cost`.
- `/stats` reste local, sans requête au fournisseur, sans modification du préfixe ni des compteurs, et sans recopie de chemins, arguments, commandes ou contenus dans les mesures.
- La vue reste lisible sur largeur étroite et avec `NO_COLOR`. Les couleurs ne sont jamais le seul signal.
- Les tests existants ne doivent pas figer l’ancienne répartition de `/context` en plein écran : adapter les tests concernés à la nouvelle séparation tout en continuant de couvrir le mode texte interactif.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec fournisseur simulé. Vérifier qu’en plein écran `/context` ne contient plus aucune mesure de tokens ni d’occupation, alors que le mode texte interactif conserve ses mesures dans `/context`.

Vérifier dans `/stats` l’occupation courante, le pic (après hausse puis baisse d’occupation, par exemple après compactage), le cumul de session (compactages inclus) distinct du cumul de tour, ainsi que le comportement de `/clear` (occupation et pic remis à zéro, cumul de session conservé). Couvrir les compteurs présents, nuls, absents et incomplets (dont `CacheWrite: nil` et le cas Messages ventilé) via le helper partagé avec `/cost`, les octets par section du prompt structuré avec texte multioctet et échanges d’outils sans conversion en tokens, l’absence de contenu synthétique dans les statistiques, la largeur étroite, `NO_COLOR`, l’absence de requête au fournisseur et l’absence de modification du préfixe ou des compteurs.

## Acceptation fonctionnelle — Auteur de Maki

- En plein écran, ouvrir `/context` après un échange : seul le contenu du prochain envoi apparaît (instructions, `AGENTS.md`, définitions d’outils et messages), sans mesure de tokens ni d’occupation.
- Ouvrir `/stats` : retrouver l’occupation courante, le pic, la fenêtre, le pourcentage, le reste ou dépassement estimé, les compteurs de la dernière inférence (entrée, sortie, lecture et écriture de cache, entrée hors cache), le cumul de session (distinct du cumul de tour) et les octets du prompt structuré par section, avec `—` pour les valeurs absentes.
- Lancer un compactage suivi d’un tour plus court : l’occupation courante reflète le nouveau contexte tandis que le pic conserve le maximum atteint avant compactage.
- Lancer `/clear` : les bilans de tour, l’occupation et le pic disparaissent sans requête au fournisseur ; le cumul de session reste conservé comme celui de `/cost`.
- En mode texte interactif, vérifier que `/context` conserve son affichage actuel.
