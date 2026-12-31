# WI-058 — Reprendre une session complète par son identifiant

## Objectif

Fermer Maki, le relancer avec un identifiant et poursuivre la même conversation. Pouvoir relire le fil complet, y compris avant compactage, et vérifier séparément ce que recevra le modèle à la prochaine question.

## Périmètre

Après le WI-057, proposer `maki -session <id>` en plein écran pour ouvrir une session enregistrée, poursuivre la conversation et enregistrer les nouveaux tours sous le même identifiant. Refuser explicitement l’option hors plein écran, en entrée redirigée et sous Antigravity, sans créer ni modifier de journal. Refuser les combinaisons avec les options de choix du fournisseur, du modèle, du compte ou des outils, avec `-record`, `-logout` et `-resume`, sans créer de session de remplacement. Sans demande de reprise, garder le démarrage sur une conversation vide.

Montrer avant la reprise le projet d’origine ou l’absence de rattachement, le dossier courant, le fournisseur, le modèle, le compte et la présence de données dérivées d’outils. Ne jamais changer de dossier, de compte ou de destinataire en silence. Si le fournisseur ou le modèle d’origine est indisponible, ouvrir quand même la consultation locale du fil et du contexte et bloquer l’envoi jusqu’à un choix explicite d’un modèle disponible.

Le fil consultable est reconstruit depuis tous les tours enregistrés, y compris ceux remplacés par un compactage. Le contexte actif ne contient, après compactage, que le résumé et les échanges encore actifs, dans l’ordre enregistré. Le raisonnement affiché et les notices locales ne font pas partie du fil restauré. Exclure la restauration des processus, du système de fichiers, du cache fournisseur, des permissions et accords, du mode YOLO, de l’accord d’auto-compactage et de l’affichage du raisonnement.

## Contraintes

- Résoudre un identifiant exact dans le stockage local, jamais un chemin fourni en argument. Un identifiant inconnu, invalide, incompatible, verrouillé ou en conflit avec plusieurs fichiers ne crée pas de session de remplacement et ne modifie aucun fichier. Vérifier le format, la version, l’identité, la séquence et la chaîne d’empreintes, les bornes et la cohérence des tours et compactages avant de rendre la reprise active.
- Ne pas ignorer silencieusement une fin tronquée ou un contexte retenu non confirmé. Distinguer le dernier tour confirmé du fragment perdu ou du contexte incomplet, préserver l’original et demander une décision avant toute récupération. Refuser une corruption interne, un doublon d’identifiant ou une version inconnue sans réécriture automatique.
- Reconstruire le fil consultable et le contexte actif sans rejouer d’inférence, d’outil, de compactage ni de commande locale. Traiter les textes, arguments, résultats et chemins archivés comme des données inertes, jamais comme des commandes, des instructions à exécuter ou des chemins à ouvrir. Ne pas interpréter de séquences de terminal ni de commandes locales issues du journal.
- Revalider les consignes et les capacités locales : comparer l’instantané des consignes globales et locales et les outils proposés avec les sources et capacités actuelles. Avant toute transmission, présenter les différences, y compris le destinataire et la présence de données dérivées d’outils, et obtenir les accords requis. Ne restaurer aucun accord d’accès ou d’envoi du processus précédent. Si le contexte ne peut pas être représenté fidèlement, permettre sa consultation locale et bloquer l’envoi plutôt que supprimer des éléments.
- Distinguer les mesures historiques de la fenêtre du modèle actif : restaurer les mesures enregistrées comme mesures passées, sans les présenter comme l’occupation ou la fenêtre du modèle actif. Ne pas confondre le fil complet avec le contexte actif ni avec l’export JSON du WI-104.
- Après une nouvelle réponse réussie, prolonger la même session une seule fois, sous le même identifiant et avec le verrou tenu. Générer un nouvel identifiant de transport, distinct de l’identifiant portable et de celui du processus précédent. Une annulation, une erreur de chargement ou un échec d’écriture laisse le journal intact et signale la divergence.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests), avec stockage temporaire, horloge injectable et fournisseurs simulés. Comparer deux exécutions du même scénario, avec et sans redémarrage : mêmes consignes applicables, même fil consultable, mêmes messages actifs dans le même ordre, mêmes mesures historiques distinctes de la fenêtre active et une seule nouvelle question. Vérifier qu’aucune inférence, action d’outil, compaction ni commande locale n’est rejouée et que le nouvel identifiant de transport diffère.

Couvrir compactage (tours antérieurs consultables, contexte actif réduit au résumé et à la suite), lots d’outils, contexte retenu non confirmé, changement de consignes ou d’outils, projet déplacé ou différent, fournisseur, modèle ou compte indisponible, choix explicite d’un modèle disponible, identifiant inconnu ou invalide, fin tronquée, version future, corruption interne, doublon d’identifiant, session déjà ouverte, conflits d’options et refus hors plein écran. Vérifier l’absence de restauration des permissions, accords, YOLO, accord d’auto-compactage et raisonnement, ainsi que l’absence de création ou de modification de fichier en cas d’échec.

## Acceptation fonctionnelle — Auteur de Maki

- Relever l’identifiant, le fil, `/context` et les mesures dans `/stats` après deux tours synthétiques. Quitter, reprendre par identifiant et comparer avant toute nouvelle question : les deux tours figurent dans le fil et le contexte actif sans nouvelle génération, et les mesures sont présentées comme historiques.
- Ajouter un troisième tour, quitter et reprendre le même identifiant : chaque tour apparaît une seule fois. Un lancement sans identifiant ne reprend rien implicitement.
- Reprendre une session d’essai compactée : retrouver les anciens échanges à la lecture du fil, mais seulement le résumé et la suite dans le contexte actif.
- Fournir un identifiant inconnu ou lancer `-session` hors plein écran : constater l’erreur explicite, sans création d’une session vide ni modification d’un journal.
- Rendre le modèle d’origine indisponible : la consultation locale reste possible, l’envoi reste bloqué jusqu’à un choix explicite, sans suppression d’éléments du contexte.
