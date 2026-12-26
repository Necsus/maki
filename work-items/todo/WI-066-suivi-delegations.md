# WI-066 — Suivre les missions depuis la session principale

## Objectif

Pouvoir expliquer quel Maki a travaillé sur quelle mission, ce qu’il a renvoyé au parent et ce que la délégation a coûté en temps et en tokens, même après un arrêt.

## Périmètre

Après les WI-050 et WI-065, étendre le bilan du tour aux missions du parent. Si la reprise des WI-057 et WI-058 existe, vérifier le comportement après réouverture d’une session enregistrée. Faire valider la présentation et les métadonnées conservables. Exclure les sessions enfants autonomes, le stockage des flux intermédiaires, les tâches persistantes et la télémétrie distante.

## Contraintes

- Relier chaque appel `delegate` à une mission distincte. Montrer son fournisseur, son modèle, sa progression et son issue. Distinguer « rapport reçu localement », « transmis au parent » et « réponse finale obtenue ». Distinguer une mission bloquée avant lancement d’une inférence déjà envoyée.
- Afficher séparément l’attente de confirmation, la durée de la mission et celle de l’inférence enfant. Ne pas additionner des durées imbriquées. Appliquer les mesures de latence et de débit du WI-050 à chaque inférence disponible.
- Distinguer les tokens du parent de ceux des enfants, par fournisseur et modèle. Signaler les données absentes et les différences possibles de tokenisation. Ne pas ajouter la fenêtre ou les tokens internes de l’enfant à l’occupation du parent. Seul le contenu effectivement renvoyé au parent entre dans sa prochaine requête.
- Une interruption conserve le bilan local de l’essai séparément du dernier tour réussi. Ne pas recopier le contenu de la mission dans les statistiques. Appliquer `/clear` selon les WI-050 et WI-057.
- À la reprise, restituer uniquement les appels et résultats de tours réussis dont la conservation était autorisée. Marquer les missions comme passées. Ne pas recréer de processus, d’accord ou de requête à partir du journal. Un refus de conservation ne doit pas être contourné par le bilan.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec horloge, processus et fournisseurs simulés. Comparer un tour direct, un tour avec deux missions, une erreur enfant, un refus de retour et un échec du parent après transmission. Contrôler les durées imbriquées, les statistiques partielles, l’occupation et l’absence de contenu dans les mesures. Si disponible, reprendre un journal synthétique et compter les lancements et les envois avant la prochaine question : zéro.

## Acceptation fonctionnelle — Auteur de Maki

- Comparer une réponse directe à une délégation réussie : distinguer les deux inférences du parent de celle du sous-agent et retrouver le destinataire de chaque envoi.
- Refuser la transmission d’un rapport reçu : le bilan indique que la mission a eu lieu mais que son résultat n’a pas été envoyé au modèle principal. Le contexte réussi reste intact.
- Si la persistance est disponible, reprendre une session d’essai contenant une délégation réussie : le rapport autorisé est consultable sans relancer le sous-agent.
