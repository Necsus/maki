# WI-047 — Modifier un passage précis avec `edit`

## Objectif

Permettre au modèle d’appliquer un remplacement localisé sans interrompre l’utilisateur à chaque écriture. L’utilisateur valide le plan en conversation. Maki contrôle le périmètre d’accès et montre la modification effectuée, sans interpréter le texte du plan comme une permission technique.

## Périmètre

Après le WI-046, ajouter `edit` au catalogue commun et l’activer par défaut comme `read` sur les plateformes et routes compatibles. Le harnais applique les mêmes contrôles sur chaque route. Accepter tout fichier ordinaire existant dont le contenu est du texte UTF‑8 sans octet NUL, quelle que soit son extension ou en l’absence d’extension. Exiger un texte source non vide, une occurrence exacte et unique et un remplacement littéral. Exclure la création, la suppression de fichier et les modifications multiples.

## Permissions

- **Dans le périmètre automatique**, `edit` lit, prépare la différence et écrit sans confirmation. Reprendre les règles de chemin de `read` sur le dossier de lancement, les noms et les exclusions `.gitignore`, sans filtrer les extensions. Aucun `read` préalable n’est requis.
- **Hors périmètre**, si les règles de chemin de `read` permettent une exception, demander un seul accord avant d’ouvrir la cible. Montrer le chemin, le motif, le texte à remplacer, son remplacement, le destinataire et le statut transmissible. Préciser que l’accord autorise la lecture locale puis l’écriture sans seconde confirmation. Proposer les choix du WI-046 : cet appel, la session si disponible, ou le refus. En cas de refus, arrêter le tour sans ouvrir la cible ni transmettre de résultat.
- **Accord de session.** Appliquer les règles du WI-046 : même outil `edit`, même exception, mêmes arguments (chemin et deux textes), même dossier de lancement et même destinataire. Signaler chaque réutilisation, refaire les contrôles et permettre la révocation via `/permissions`. Un accord de lecture ou de parcours ne vaut jamais accord d’écriture.
- **Refus sans dérogation.** Conserver les interdictions de chemin de `read`, notamment les liens et les cibles ambiguës. Aucun accord ne contourne les contrôles propres à l’écriture. La validation textuelle du plan n’élargit pas le périmètre et Maki ne vérifie pas qu’un appel respecte ce plan.

## Politique d’écriture approuvée

- **Plateformes.** Activer `edit` uniquement sur macOS et Linux, sans nouvelle dépendance. Refuser l’opération si les contrôles ou le remplacement atomique ne sont pas possibles.
- **Limites.** Accepter les fichiers UTF‑8 de 1 Mio maximum avant et après remplacement. Si l’aperçu local complet dépasse 16 Kio, refuser la modification plutôt que tronquer l’aperçu.
- **Métadonnées.** Préserver le propriétaire, le groupe et les permissions. Refuser les fichiers avec une liste de contrôle d’accès (ACL), des attributs étendus ou des drapeaux spéciaux.
- **Écriture.** Une fois les permissions et le remplacement vérifiés, écrire le résultat complet dans un fichier temporaire du même dossier. Préserver les octets hors remplacement. Ne remplacer la cible que par renommage atomique, après le contrôle final.
- **Contrôle final.** Juste avant le renommage, vérifier l’identité de la cible et comparer tous ses octets à ceux lus pour l’aperçu. Au moindre écart, signaler un conflit et ne rien remplacer, même si le passage visé est resté identique.

**Risque accepté sur les deux plateformes :** le renommage atomique évite de publier un fichier partiellement écrit. Il n’empêche pas d’écraser une modification externe survenue entre le dernier contrôle et le renommage. Pour garder le mécanisme simple, Maki ne coordonne pas de verrouillage avec les autres éditeurs et ne crée pas de sauvegarde automatique.

## Contraintes

- Préparer l’aperçu localement avant l’écriture. Dans le fil, montrer le chemin et la différence exacte appliquée. Distinguer absence de changement, échec et modification effective. Ne transmettre au modèle ni l’aperçu ni de contenu local supplémentaire.
- Limiter le tour à une mutation, suivie au plus d’une inférence de réponse finale sans autre exécution. Ne renvoyer qu’un statut borné. Le fil distingue la mutation de la relance. Un changement de fournisseur conserve le contexte sans rejouer la modification ni transférer l’accord. Si la relance échoue, signaler que la modification reste sur disque, sans réessai ni annulation implicite.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) uniquement sur des fichiers temporaires synthétiques avec un fournisseur simulé. Vérifier l’absence de dialogue pour des fichiers texte admissibles comme `main.go` et `Makefile`. Vérifier le refus sans écriture d’un fichier contenant un octet NUL ou du texte UTF‑8 invalide, même avec une extension `.txt`. Hors périmètre, couvrir le refus avant ouverture, l’accord ponctuel, la réutilisation et la révocation d’un accord de session. Vérifier qu’un autre remplacement, un autre destinataire ou un accord `read` ne dispense pas de confirmation.

Comparer les octets avant et après. Couvrir zéro, une et deux occurrences, fins de ligne, substitution de cible, modification concurrente, panne d’écriture et échec après mutation. Simuler notamment un changement hors du passage visé entre l’aperçu et le contrôle final : Maki doit signaler le conflit et conserver la version concurrente. Tester les seuils de taille et le refus des métadonnées non prises en charge. Vérifier la préservation du propriétaire, du groupe et des permissions, le nombre de remplacements de la cible et le contenu du retour au modèle.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un dossier jetable du périmètre automatique, demander un remplacement unique dans `main.go`, puis dans `Makefile` au tour suivant : aucun dialogue de permission ne s’ouvre et seule la différence affichée dans le fil apparaît sur disque.
- Sur une copie jetable ignorée par `.gitignore`, refuser `edit` : le fichier reste identique. Répéter la demande et autoriser cet appel : Maki applique le remplacement sans autre confirmation.
- Sur une route qui permet les accords de session, autoriser le même appel hors périmètre pour la session. Rétablir la copie initiale et répéter l’appel à l’identique : Maki signale la réutilisation sans redemander d’accord. Révoquer l’accord via `/permissions`, rétablir la copie et recommencer : le dialogue revient.
- Demander un remplacement dont le texte apparaît deux fois : Maki signale l’ambiguïté sans modifier le fichier.
