# WI-057 — Enregistrer une conversation sous un identifiant stable

## Objectif

Pouvoir quitter Maki après un tour réussi et retrouver sur disque tout ce qui sera nécessaire pour reprendre la conversation, même si le dossier du projet change de nom.

## Périmètre

Après le WI-012, distinguer la session de conversation du processus, du profil fournisseur et du [choix mémorisé](../../GUIDE.md#lancement). Rendre l’identifiant et l’état de sauvegarde consultables localement, par exemple avec `/session`. Exclure les scripts, la reprise automatique, les branches et la synchronisation.

**Proposition à arbitrer avant réalisation :** un UUID aléatoire par session et un journal JSONL versionné par UUID, dans un répertoire privé de données utilisateur hors du dépôt. Un enregistrement complet par tour évite de réécrire la conversation. Le journal reste transportable sans base annexe. Reconsidérer SQLite si la recherche transversale ou les écritures concurrentes le justifient.

Faire valider l’emplacement par plateforme, la protection au repos, la conservation et l’effacement, les limites de taille et le mode d’activation. Recommandation : conserver le fonctionnement en mémoire par défaut et proposer l’enregistrement explicite dès le lancement. Un fichier JSONL en clair peut exposer toute la conversation.

## Contraintes

- Afficher le mode actif avant le premier échange. Sans accord de conservation, ne rien écrire de la conversation. Distinguer accord de conservation et autorisation d’envoi. Ne pas enregistrer d’identifiants d’accès, d’accords, d’enveloppes HTTP ni de traces. Prévenir que les messages eux-mêmes peuvent contenir des secrets.
- Séparer l’identité portable de la session de son rattachement local au projet. Ne dériver l’ID ni du chemin ni du fournisseur. Ne jamais le substituer à un identifiant de protocole tel que celui du WI-027.
- Conserver dans l’ordre les tours adoptés après affichage, leur fournisseur et modèle, les mesures disponibles et les changements qui déterminent le contexte actif. Si ces mécanismes existent, conserver les paires appel/résultat indivisibles et les compactages réussis avec la limite des échanges remplacés. Ne pas sauvegarder les fragments d’un tour échoué.
- Respecter les restrictions de conservation des résultats d’outils et des instructions. Si un élément indispensable ne peut pas être enregistré, avertir avant sa conservation et ne pas présenter la reprise comme complète. Ne pas contourner les WI-014 et WI-046.
- Proposer que `/clear` laisse la session enregistrée intacte et démarre une conversation vide sous un nouvel ID. Annoncer explicitement que vider le contexte ne supprime pas l’ancienne conversation du disque. Documenter le cycle de vie retenu dans le README et le guide.
- Empêcher deux écrivains de modifier simultanément la même session. Sur panne ou interruption, préserver le dernier état confirmé, signaler toute divergence avec la mémoire et ne pas ajouter de tour au-delà d’une lacune non résolue.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec stockage temporaire et fournisseurs simulés. Vérifier deux sessions dans le même dossier, changement de modèle, tour interrompu, `/clear`, accès concurrent, collision d’ID et écriture partielle ou refusée. Comparer les enregistrements à la conversation adoptée. Vérifier l’absence de journal en mode éphémère et en entrée redirigée.

## Acceptation fonctionnelle — Auteur de Maki

- Enregistrer deux tours synthétiques : consulter le même ID et le dernier tour sauvegardé après chaque réponse. Interrompre le troisième tour : le dernier point de reprise reste le deuxième.
- Lancer `/clear` : constater que le contexte est vide et que le sort de la session précédente est annoncé sans ambiguïté.
- Démarrer en mode éphémère : l’état indique qu’aucune reprise sur disque ne sera possible.
