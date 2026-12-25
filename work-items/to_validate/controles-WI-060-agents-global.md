# Recette du [WI-060](WI-060-agents-global.md)

Arbitrage retenu : dossier utilisateur `~/.maki/` (avec `~/.maki/state.json` et `~/.maki/AGENTS.md`) et chargement automatique en mode interactif, sans confirmation. Utiliser un `HOME` temporaire (ex. `HOME=$(mktemp -d)`) pour ne pas toucher aux fichiers personnels.

- [ ] Dans un `HOME` d’essai, créer `~/.maki/AGENTS.md` avec une consigne reconnaissable. Lancer Maki depuis deux projets distincts : avant le premier envoi, `/context` affiche cette consigne globale séparément de l’instruction de Maki, sans chemin absolu dans les instructions transmises.
- [ ] Modifier `~/.maki/AGENTS.md` pendant la conversation puis taper `/clear` : `/context` conserve la version initiale. Quitter et relancer Maki : la modification est prise en compte.
- [ ] Lancer Maki dans un `HOME` sans `~/.maki/AGENTS.md`, puis avec un fichier invalide (ex. lien symbolique, binaire ou taille supérieure à 32 Kio) : sans fichier, le préfixe habituel reste inchangé ; avec un fichier invalide, l’accueil et `/context` indiquent le motif d’inactivité sans contenu partiel.
