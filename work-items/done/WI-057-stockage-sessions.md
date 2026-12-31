# WI-057 — Enregistrer une conversation sous un identifiant stable

## Objectif

Pouvoir quitter Maki après un tour réussi et retrouver sur disque tout ce qui sera nécessaire pour reprendre la conversation, même si le dossier du projet change de nom, indépendamment du fournisseur, du modèle et du choix mémorisé.

## Périmètre

Après le WI-012, en cohérence avec les WI-102 et WI-104, distinguer la session de conversation du processus, du profil fournisseur, du choix mémorisé dans `state.json`, de l’identité de transport (`Conversation.sessionID` utilisé par OpenCode, WI-027) et de la session ACP d’Antigravity. En plein écran, rendre l’identité et l’état de sauvegarde consultables localement avec `/session`.

L’enregistrement est activé explicitement au lancement par `-record`, sans être mémorisé dans `settings.json` ou `state.json`. Le fonctionnement en mémoire reste le défaut. Hors plein écran, notamment en mode texte, en entrée redirigée et sous Antigravity, `-record` échoue avec un message explicite sans créer de fichier. `/session` est en lecture seule et indique l’identifiant, le mode actif (mémoire seule ou enregistré), le chemin ou l’état d’erreur et le dernier tour confirmé.

Stockage retenu : un UUID aléatoire par session et un journal JSONL versionné par UUID dans un répertoire privé hors du dépôt, `~/.maki/sessions/<uuid>.jsonl` (répertoire `0700`, fichier `0600` là où la plateforme le permet). Un ajout complet par tour ou événement, sans réécrire les enregistrements précédents. Le journal reste lisible et transportable sans base annexe. Reconsidérer SQLite si la recherche transversale ou les écritures concurrentes le justifient.

Séparer les données portables des données locales : le `.jsonl` ne contient aucun chemin absolu du dossier de projet. Le rattachement au dossier courant vit dans un fichier local distinct par session, par exemple `~/.maki/sessions/<uuid>.project`, remplaçable et jamais copié avec le journal. Son absence laisse la session reprenable par identifiant, non rattachée à un projet local.

Conservation retenue : pas de chiffrement au repos en v1, pas de purge ni de rotation automatique, suppression manuelle documentée, limite de taille par enregistrement documentée avec refus explicite sans troncature. Un journal JSONL en clair peut exposer toute la conversation, les consignes et les résultats d’outils.

Exclure les scripts, la reprise par identifiant (WI-058), la liste et le sélecteur (WI-059), la portabilité entre environnements (WI-062), les branches, la synchronisation, le renommage, la suppression et la recherche dans le contenu.

## Contraintes

- Afficher le mode actif avant le premier échange : au lancement avec `-record`, annoncer l’identifiant et l’enregistrement ; dans tous les cas, permettre de consulter `/session`. Sans accord de conservation (`-record` ou reprise explicite), ne rien écrire de la conversation et ne pas créer le répertoire `sessions`. Distinguer accord de conservation et autorisation d’envoi. Ne jamais enregistrer d’identifiants d’accès, de jetons, d’accords, d’enveloppes HTTP, de traces, de raisonnement affiché ni d’identifiant de transport. Prévenir que les messages, les consignes et les résultats d’outils peuvent contenir des secrets.
- Identité portable : UUID aléatoire indépendant du chemin, du fournisseur, du modèle et du profil. Ne jamais le substituer ni le réutiliser comme identifiant de protocole ; générer un nouvel identifiant de transport à chaque lancement, chaque `/clear` et chaque reprise. Empêcher toute collision par création exclusive sans écraser un fichier existant. Refuser un identifiant déclaré par plusieurs fichiers du stockage local, sans en choisir un ni en réécrire aucun.
- Format v1 auto-descriptif et borné : en-tête versionné (format, version, identifiant, date de création) puis enregistrements typés (`turn`, `compact`, contexte retenu non confirmé), chacun avec un numéro de séquence et une empreinte chaînée. Le format documenté permet de détecter une ligne tronquée, une lacune, un désordre ou une divergence sans réécrire le journal. Documenter le format dans le README et le guide.
- Conserver dans l’ordre les tours adoptés après affichage : question, lots d’appels d’outils avec appels et résultats indivisibles, réponse finale, fournisseur, modèle, profil et effort de raisonnement du tour, mesures brutes disponibles (utilisation par inférence, estimation et fenêtre historiques, en distinguant absence et zéro), instantané des consignes globales et locales (source, statut, contenu) et noms des outils proposés. Enregistrer chaque compactage réussi comme un enregistrement distinct contenant le résumé généré et la limite des échanges remplacés, afin que le WI-058 distingue le fil complet du contexte actif.
- Ne pas enregistrer les fragments de réponse ni les appels non exécutés d’un tour échoué. Enregistrer séparément, marqué non confirmé, un contexte retenu après une mutation déjà exécutée, afin qu’une reprise ne le perde pas et ne le présente pas comme un tour terminé.
- Respecter les restrictions de conservation des résultats d’outils et des instructions. Si un élément indispensable ne peut pas être enregistré, avertir avant sa conservation et ne pas présenter la reprise comme complète. Ne pas contourner les WI-014 et WI-046.
- `/clear` laisse la session enregistrée intacte et démarre une conversation vide sous un nouvel identifiant. En mode enregistré, clôturer l’enregistrement courant et créer un nouvel en-tête pour le nouvel identifiant ; annoncer explicitement que vider le contexte ne supprime pas l’ancienne conversation du disque et donner son identifiant. En mode mémoire, annoncer qu’aucune reprise sur disque n’est possible. Documenter le cycle de vie retenu dans le README et le guide.
- Empêcher deux écrivains de modifier simultanément la même session par un verrou exclusif tenu pendant la vie de la session. Un second écrivain échoue explicitement sans modifier le journal. Sur panne, écriture refusée ou interruption, préserver le dernier état confirmé, signaler dans `/session` la divergence avec la mémoire et ne pas ajouter de tour au-delà d’une lacune non résolue. Ne jamais tronquer ni réparer automatiquement.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec stockage temporaire, horloge injectable et fournisseurs simulés. Vérifier deux sessions dans le même dossier, changement de modèle, tour avec lot d’outils, changement des consignes, contexte retenu après échec sur mutation, tour interrompu sans fragment, compactage et sa limite, `/clear`, accès concurrent sur une même session, collision et doublon d’identifiant, écriture partielle ou refusée, dépassement de limite et divergence. Comparer les enregistrements à la conversation adoptée. Vérifier l’absence de journal, de répertoire et de fichier en mode éphémère, en entrée redirigée et pour `-record` hors plein écran. Vérifier l’absence de clés, jetons, enveloppes, traces, raisonnement et identifiant de transport dans le journal, les permissions `0600`/`0700` sur Unix, la séquence et la chaîne d’empreintes, et l’absence d’enregistrement sous Antigravity.

## Acceptation fonctionnelle — Auteur de Maki

- Lancer Maki en plein écran avec `-record` et deux tours synthétiques : consulter `/session` et retrouver le même identifiant et le dernier tour confirmé après chaque réponse. Interrompre le troisième tour : le dernier point de reprise reste le deuxième et aucun fragment n’est enregistré.
- Lancer `/clear` : constater que le contexte est vide, que la session précédente reste sur disque sous son identifiant et que le nouvel identifiant est annoncé sans ambiguïté.
- Démarrer sans `-record` : `/session` indique qu’aucune reprise sur disque n’est possible et aucun fichier de session n’est créé.
- Fermer Maki en mode enregistré, vérifier que le journal ne contient pas le chemin du dossier de projet et que le rattachement local est séparé ; renommer le dossier laisse le journal intact sous le même identifiant.
