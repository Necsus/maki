# WI-071 — Découpler les outils natifs des protocoles fournisseurs

## Objectif

Définir chaque outil une seule fois dans le harnais. Un nouveau fournisseur qui utilise un protocole déjà pris en charge doit pouvoir réutiliser les outils natifs sans connaître leur nom, leurs arguments ni leurs permissions. Un nouvel outil utilisant les types de paramètres existants ne doit nécessiter aucun changement dans les fournisseurs.

## Périmètre

Partir du [catalogue du WI-041](../done/WI-041-catalogue-outils.md). Unifier la déclaration des capacités des modèles, donner au harnais une représentation commune des définitions, appels et résultats, puis adapter le protocole Responses à ce contrat. Conserver `read` sur Ollama comme référence et démontrer la réutilisation avec un second fournisseur simulé. Documenter dans le [guide de développement](../../DEVELOPPEMENT.md) ce qui relève de l’outil, du protocole et du fournisseur.

Appliquer à `read` la même règle sur toute route compatible, locale ou distante. À cette étape, seul Ollama annonce des outils parmi les fournisseurs réels, y compris si le serveur déclare le modèle distant. L’activation sur les autres routes Responses, puis la prise en charge des outils dans Chat Completions et Messages, feront l’objet de travaux distincts. Ne pas ajouter d’outil exécutable.

## Contraintes

- La vérification d’un modèle renvoie en une seule opération ses capacités pour la route retenue, dont la prise en charge des outils et la fenêtre statique si elle est connue. Permettre de renseigner les deux à la fois. Conserver la vérification différée après sélection et les mesures dynamiques de fenêtre. Une capacité d’outils inconnue laisse la conversation utilisable sans outils.
- Le fournisseur détermine les capacités à partir du modèle et de la route. Le harnais combine ces capacités avec les choix de session et les restrictions de plateforme et de mode, sans tester le nom du fournisseur. `/tools` explique l’état obtenu. `/context` et l’envoi utilisent la même sélection ordonnée, sans requête supplémentaire pour l’inspection.
- Le harnais manipule des données Go structurées, sans imposer l’enveloppe JSON de Responses. Le contrat d’arguments sert à la fois à décrire l’outil et à contrôler l’appel. Conserver le nom, l’identifiant, les arguments et le lien entre chaque appel et son résultat, y compris dans l’historique.
- L’adaptateur de protocole encode les définitions et l’historique, puis traduit le flux en texte, demandes d’outils et mesures communes. Préserver la distinction entre appel confirmé, appel incomplet et texte ressemblant à un appel. Ne pas ajouter de registre dynamique ni de dépendance.
- Seul le harnais valide chaque appel contre les outils proposés pour cette inférence, applique les règles propres à l’outil et l’exécute. Limiter le tour à un appel et une relance. Ne rien exécuter pendant un compactage. Ne proposer aucun outil en entrée redirigée, en mode texte ou en `-debug`.
- Fixer la racine au dossier de lancement pour toute la session. Autoriser `read` dans ce dossier et ses sous-dossiers, sans répertoire réservé. Conserver les [restrictions de lecture](../../GUIDE.md#observer-une-lecture), notamment les fichiers ordinaires UTF-8 `.txt` ou `.md`, les exclusions de noms, le refus des liens et les plafonds de volume. Refuser toute sortie de la racine ou substitution de cible.
- Pour `read`, seul `path` est obligatoire. Appliquer `start_line=1` et `line_count=200` si ces paramètres sont omis, sans modifier les arguments d’origine dans l’historique. Lire et transmettre l’extrait sans confirmation quand l’outil est proposé et l’appel valide. `-tools=` et `/tools disable read` permettent de prévenir de nouvelles lectures.
- Afficher dans le fil le nom de l’outil, les arguments effectifs et le statut local avant la réponse finale. Ne pas recopier le résultat dans cette trace ni ajouter la trace au contexte. Distinguer une lecture réussie d’une relance échouée. Conserver les mesures des deux inférences d’un tour réussi et le contexte précédent en cas d’échec.
- Changer de modèle ou de fournisseur conserve le contexte. Le prochain envoi reprend les extraits et les résumés qui en dérivent sans nouvel accord. Sans outils, transmettre les anciens appels et résultats en texte sans les rejouer. `/clear` retire l’historique sans modifier la sélection d’outils.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests), sans serveur ni clé réelle.

- Simuler un fournisseur qui annonce à la fois les outils et une fenêtre statique. Vérifier les deux capacités après une seule vérification du modèle. Couvrir aussi la capacité inconnue, la route sans outils et la mesure dynamique de fenêtre.
- Faire passer le même tour par Ollama simulé et un second fournisseur de test utilisant le même adaptateur Responses. Ajouter un outil fictif au seul catalogue de test. Comparer les définitions de `/context` aux requêtes, leur ordre et leur stabilité à la relance. Vérifier le traitement choisi, l’association appel/résultat et les mesures des deux inférences.
- Sur une arborescence temporaire, tester la racine et un sous-dossier, le chemin seul et chaque paramètre facultatif, les bornes, les liens, les changements de cible et les chemins exclus. Simuler des modèles Ollama locaux et distants. Comparer les arguments effectifs du fil à l’appel d’origine, vérifier l’absence d’extrait dans la trace et distinguer l’échec local de l’échec de relance.
- Vérifier qu’un appel non annoncé, désactivé, incomplet, multiple, mal formé ou hors périmètre ne produit aucun résultat envoyé. Vérifier qu’une seconde demande arrête le tour et qu’un échec ne modifie pas le contexte. Après changement de destinataire, contrôler l’envoi d’un extrait puis, dans un autre scénario, d’un résumé dérivé, sans nouvel accès au fichier. Rejouer les tests de `/clear`, de compactage et des modes sans outils.
- Vérifier que les fournisseurs réels autres qu’Ollama restent sans outils à cette étape, sans régression de la conversation texte ni exposition d’extraits dans les traces.

## Acceptation fonctionnelle — Auteur de Maki

- Avec un modèle Ollama compatible, suivre la [lecture d’essai](../../GUIDE.md#observer-une-lecture). Comparer `/context` avant et après : le contrat de `read` reste identique, l’appel et le résultat portent le même identifiant et les mesures des deux inférences sont distinctes.
- Relancer avec `-tools=` sur le même modèle. Après une question ordinaire, vérifier que `/context` ne propose rien. Saisir `/tools enable read` : seul `path` est obligatoire dans `/context`. Demander de lire `docs/fictif.txt` avec le chemin seul. Si le modèle omet la plage, le fil indique les valeurs 1 et 200 et le statut « exécuté », sans confirmation. `/context` montre l’appel d’origine et le résultat.
- Demander `read` sur `../hors-racine.txt`. Si le modèle émet cet appel, Maki signale l’échec dans le fil et `/context` conserve le tour réussi précédent sans la tentative ni son résultat.
- Avec uniquement des données fictives en mémoire, changer de fournisseur sans `/clear`. Vérifier dans `/context` que l’extrait reste présent. Poser une question ordinaire : aucune nouvelle confirmation de lecture ni réexécution de l’ancien appel.
- Après `/clear`, choisir un couple sans outils et poser une question ordinaire. Vérifier que la conversation fonctionne, que `/tools` signale l’indisponibilité et que `/context` ne présente aucune définition active.
