# WI-058 — Reprendre une session complète par son identifiant

## Objectif

Fermer Maki, le relancer avec un ID et poursuivre la même conversation. Pouvoir relire le fil complet et vérifier séparément ce que recevra le modèle à la prochaine question.

## Périmètre

Après le WI-057, proposer `maki --session <id>` pour ouvrir une session enregistrée en mode interactif. Faire valider la syntaxe, les conflits avec les options de lancement et le traitement d’un projet déplacé ou d’un modèle indisponible. Sans demande de reprise, garder le démarrage sur une conversation vide. Exclure la restauration de processus, du système de fichiers et du cache fournisseur.

## Contraintes

- Résoudre un ID exact dans le stockage local, jamais un chemin fourni en argument. Un ID inconnu, invalide ou incompatible ne crée pas de session de remplacement. Vérifier version, identité, ordre, bornes et cohérence des tours avant de rendre la reprise active.
- Ne pas ignorer silencieusement une fin tronquée. Distinguer le dernier tour confirmé du fragment perdu, préserver l’original et demander une décision avant récupération. Refuser une corruption interne ou une version inconnue sans réécriture automatique.
- Reconstruire le fil consultable et le contexte actif sans rejouer d’inférence, d’outil ou de compactage. Après compactage, garder les échanges antérieurs consultables, mais ne renvoyer que le résumé et les échanges encore actifs. N’interpréter ni commandes locales ni séquences de terminal issues du journal.
- Montrer le projet, le fournisseur et le modèle d’origine avant de poursuivre. Ne pas changer de dossier, de compte ou de destinataire en silence. Si le contexte ne peut pas être représenté fidèlement, permettre sa consultation locale et bloquer l’envoi plutôt que supprimer des éléments.
- Revalider les instructions et les capacités locales. Ne restaurer aucun accord d’accès ou d’envoi du processus précédent. Avant transmission, signaler les différences et obtenir les accords requis, y compris pour les données dérivées d’outils. Ne pas confondre mesures historiques et fenêtre du modèle actif.
- Après une nouvelle réponse réussie, prolonger la même session une seule fois, sous le même ID. Une annulation ou une erreur de chargement laisse le journal intact.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Comparer deux exécutions simulées du même scénario, avec et sans redémarrage : mêmes instructions applicables, mêmes messages actifs dans le même ordre et une seule nouvelle question. Couvrir compactage, résultats d’outils, changement de projet ou de destinataire, ID invalide, journal tronqué, version future et session déjà ouverte. Vérifier qu’aucune action enregistrée n’est rejouée.

## Acceptation fonctionnelle — Auteur de Maki

- Noter l’ID et `/context` après deux tours synthétiques. Quitter, reprendre par ID et comparer le fil et `/context` avant toute nouvelle question : les deux tours sont présents sans nouvelle génération.
- Ajouter un troisième tour, quitter et reprendre le même ID : chaque tour apparaît une seule fois. Un lancement sans ID ne reprend rien implicitement.
- Reprendre une session d’essai compactée : retrouver les anciens échanges à la lecture, mais seulement le résumé et la suite dans le contexte actif.
- Fournir un ID inconnu : constater l’erreur explicite, sans création d’une session vide sous cet ID.
