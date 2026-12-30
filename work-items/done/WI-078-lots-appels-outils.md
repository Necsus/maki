# WI-078 — Traiter plusieurs appels d’outils dans une même inférence

## Objectif

Lorsqu’un modèle demande par exemple six lectures dans une même réponse, exécuter ces appels et lui renvoyer les six résultats ensemble. Observer la différence entre un lot d’appels choisis d’avance et une chaîne où le modèle choisit chaque appel après avoir reçu le résultat précédent.

## Périmètre

Après le [WI-045](../done/WI-045-boucle-multi-outils.md), accepter jusqu’à huit appels structurés dans une même inférence, comme le permettent déjà les décodeurs. Exécuter les appels du lot séquentiellement dans l’ordre, un à la fois, puis transmettre les résultats dans une seule requête de suivi. Autoriser les outils sans mutation disposant d’une validation statique préalable (`read`, `ls`, `find`, `grep`, `bash` et `powershell`) sur les routes qui les proposent déjà. Ne pas introduire de parallélisme, d’`edit`/`write` en lot, de changement de permissions ni de plafond cumulé par tour.

## Contraintes

- Avant tout accès, vérifier que le flux est confirmé et que le lot est complet et dans la limite. Vérifier pour tous les appels l’outil proposé, l’identifiant unique dans le lot et le contexte, les arguments et les règles de chemin vérifiables sans accès. Si cette validation échoue, n’exécuter aucun appel du lot.
- À l’exécution, appliquer les permissions (accord ponctuel par commande shell en mode Normal), le confinement effectif et les limites propres à chaque outil. Si un appel est refusé, échoue ou est interrompu, ne pas exécuter les appels suivants et n’envoyer aucun résultat du lot. Une commande shell déjà lancée conserve ses effets locaux et le lot reste marqué comme ayant un effet de bord quel que soit son rang dans le lot. Le fil montre les accès locaux déjà effectués et indique que leurs résultats n’ont pas été envoyés. Si l’arrêt survient pendant une requête de suivi, distinguer son envoi incertain des résultats déjà transmis.
- Associer chaque résultat à son identifiant et préserver l’ordre du lot, y compris au changement de fournisseur. Sur les routes avec outils, encoder le lot comme issu d’une seule réponse du modèle ; sur les autres, transporter l’historique en texte, sans rejouer les appels. Garder les mesures par inférence, pas par appel.
- Conserver les règles de fin du WI-045 : aucune relance sur erreur, aucun compactage en cours de tour et aucun tour partiel dans `/context`. Le fil affiche les statuts des appels dans leur ordre, sans recopier les résultats.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler un appel seul, des lots de deux, six et huit appels, puis un lot de neuf. Vérifier les accès ordonnés et l’unique requête de suivi contenant tous les résultats d’un lot réussi sur Responses, Chat Completions et Messages. Vérifier qu’un identifiant répété, un appel non proposé, des arguments invalides ou un flux non confirmé empêchent tout accès pour le lot. Simuler un échec et une interruption après un premier succès local : aucun résultat du lot ne part et le contexte précédent reste intact. Vérifier aussi une chaîne `find` puis `read` sur deux inférences et le changement de fournisseur après un lot réussi.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un dossier de données fictives, demander de lire deux fichiers dans une même réponse du modèle, puis de répondre sans autre appel. Si le modèle émet un lot et termine le tour, observer les deux succès dans l’ordre ; `/context` montre les deux paires appel/résultat rattachées à une seule inférence de demande, puis la réponse finale.
- Demander dans un même lot la lecture d’un fichier fictif présent puis d’un fichier fictif absent. Si le modèle émet ces deux appels ensemble, le fil montre le succès local du premier, l’échec du second et l’absence d’envoi de résultats pour ce lot. Le tour n’apparaît pas dans `/context`.
