# Développer Maki

- Pour les choix de conception, consulter le [cadrage](CADRAGE.md). Privilégier les changements qui permettent d’observer et de comprendre un mécanisme du harnais.
- Définir les règles des outils et des permissions dans le harnais, avec les mêmes règles par défaut pour tous les fournisseurs. Se fonder sur les capacités nécessaires, jamais sur une liste de fournisseurs autorisés.
- Avant de créer, reprendre ou déplacer un Work Item (WI), lire le [protocole AIWI de Maki](work-items/_TEMPLATE.md) et le seul WI concerné, s’il existe. Une discussion exploratoire ne crée pas de WI automatiquement.
- Pour les commandes de lancement et de validation, suivre le [README](README.md#tests). Les tests Go ne nécessitent ni serveur d’inférence ni clé réelle.
- Après toute intervention qui modifie des fichiers du projet, terminer la réponse par un message de commit court et fidèle aux changements effectués. Ne pas créer de commit sans demande explicite.
