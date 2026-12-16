# WI-011 — Distinguer occupation du contexte et réutilisation du cache

## Objectif

Voir à la fois quelle part de l’entrée le fournisseur a réutilisée et quelle place l’échange laisse pour la suite. Un cache efficace ne libère pas de place dans la fenêtre.

## Périmètre

Afficher les deux indicateurs en plein écran et leurs valeurs détaillées dans `/context`, y compris en mode texte interactif. Conserver l’inspection des messages. Ne pas modifier le contenu envoyé au modèle ni déclencher d’inférence de mesure.

Avant réalisation, vérifier pour Ollama, oMLX et OpenAI quelle source permet de connaître la fenêtre effective du modèle actif. Faire valider les sources retenues et tout appel supplémentaire nécessaire. Une capacité théorique ne suffit pas.

## Contraintes

- Conserver les [compteurs de la dernière inférence](../../GUIDE.md#contexte-et-cache). Calculer le taux de cache sur l’entrée seule et les tokens hors cache par différence. Une mesure absente vaut `—`, pas zéro. Un dénominateur nul ne donne pas de taux.
- Estimer l’occupation par `entrée + sortie` de la dernière inférence réussie, sans cumul ni soustraction du cache. Signaler l’approximation : le prochain envoi peut être tokenisé différemment. Ne pas inclure la prochaine question ni promettre une capacité de réponse.
- Si l’occupation est connue, afficher sa valeur même sans limite connue. Ne donner le taux de remplissage et le reste estimé qu’avec une fenêtre valide. Signaler un dépassement plutôt qu’afficher un reste négatif.
- Après changement de fournisseur ou de modèle, conserver les messages et compteurs historiques sans attribuer l’ancienne estimation au nouveau modèle. Attendre une mesure compatible. `/clear` vide le contexte local et ses mesures, pas le cache distant.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler deux tours, une interruption, des mesures absentes ou nulles, une fenêtre inconnue ou dépassée et un changement de modèle. Vérifier les deux interfaces et les requêtes inchangées. Pour 12 000 tokens en entrée dont 10 000 réutilisés, 2 000 en sortie et une fenêtre de 32 768, attendre 83,3 % de cache, 2 000 hors cache, environ 14 000 occupés (42,7 %) et 18 768 restants.

## Acceptation fonctionnelle — Auteur de Maki

- Après deux réponses, ouvrir `/context` : retrouver les messages et vérifier les calculs avec les seuls compteurs du dernier tour. Les deux pourcentages sont identifiables même sans couleur.
- Avec une limite inconnue, vérifier que les mesures disponibles restent lisibles sans pourcentage de remplissage inventé.
- Changer de modèle avant de poser une question : les messages restent inspectables sans estimation trompeuse pour le nouveau modèle. Lancer `/clear` : le contexte est vide.
