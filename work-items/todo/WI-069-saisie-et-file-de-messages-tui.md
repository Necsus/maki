# WI-069 — Préparer et mettre en file ses messages dans le TUI

## Objectif

Préparer les prochains messages pendant que le modèle répond, puis les envoyer dans l’ordre sans interrompre le tour en cours. Pouvoir sélectionner et copier du texte dans tout le TUI et le coller dans les champs éditables.

## Périmètre

Interface plein écran : édition du brouillon pendant la génération, `Maj+Entrée` pour insérer un saut de ligne et file de messages de suivi. Le suivi s’applique après le tour en cours ; il ne modifie pas une inférence déjà lancée. Étendre la sélection et la copie du [WI-067](WI-067-ergonomie-du-tui.md) au brouillon, aux menus, aux écrans de confirmation et aux lignes d’état, en conservant la conversation et `/context`. Le mode texte, les scripts et la persistance du brouillon ou de la file sont hors périmètre.

## Contraintes

- La fin ou l’interruption d’une génération ne doit pas effacer un brouillon non soumis. `Maj+Entrée` insère une ligne sans envoyer ni mettre en file quand le terminal transmet un événement distinct. Vérifier le geste dans Ghostty, seul puis sous Herdr. Conserver `Ctrl+J` et documenter le repli si le terminal ne distingue pas les deux touches.
- `Entrée` envoie le brouillon si Maki est disponible et que la file est vide ; pendant une génération, elle le met en file. La file affiche les messages en attente dans l’ordre d’envoi et permet de les retirer avant envoi. Un message en attente ne rejoint pas encore le contexte.
- Envoyer les messages un par un, après la fin du tour précédent, résultats d’outils et compactage éventuel compris. Une interruption ou un échec met la file en pause et laisse les messages en attente jusqu’à une reprise explicite. Aucun transfert de la file à un autre fournisseur ou modèle. Les commandes locales ne sont pas mises en file comme messages.
- Garder les gestes de sélection et les raccourcis du WI-067, dont `Ctrl+C` pour quitter. Ne copier que le texte sélectionné et visible. Un collage insère du texte dans un champ éditable, sans soumettre de message, lancer de commande ni confirmer une action. Les écrans modaux gardent la priorité sur la saisie du brouillon.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler une réponse bloquante et saisir plusieurs messages : vérifier le brouillon, l’ordre des envois, l’absence d’inférences concurrentes et l’absence de relance après interruption ou échec. Couvrir un tour avec outil, un compactage, un changement de destinataire et le retrait d’un message en attente. Tester les événements de saut de ligne, de sélection et de collage multiligne sans envoi implicite. Distinguer ces tests de la vérification des touches et du presse-papiers dans le terminal réel.

## Acceptation fonctionnelle — Auteur de Maki

- Pendant une réponse lente, écrire un brouillon et insérer un saut de ligne avec `Maj+Entrée`. Observer le brouillon intact à la fin de la réponse, sans nouvel envoi. Vérifier aussi `Ctrl+J`.
- Pendant une réponse, mettre deux messages en file avec `Entrée` : ils restent visibles dans l’ordre, puis partent chacun après la fin du tour précédent. Refaire en interrompant la réponse active : la file reste en pause jusqu’à une action explicite.
- Sélectionner et copier du texte depuis la conversation, `/context`, le brouillon et un menu. Coller dans un brouillon et vérifier que seul le texte choisi est inséré, sans déclencher d’envoi ni de commande. Vérifier que le défilement et `Ctrl+C` fonctionnent encore.
