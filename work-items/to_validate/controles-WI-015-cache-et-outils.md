# Recette du WI-015

Le premier contrôle se fait sur transport simulé : `-debug` reste incompatible avec `read` pour éviter de tracer les extraits. Pour les deux autres, suis la [lecture d’essai](../../GUIDE.md#autoriser-une-lecture-dessai) avec Ollama, sans `-debug` et avec des données fictives uniquement.

- [ ] Lancer l’[expérience sur transport simulé](../../GUIDE.md#comparer-le-préfixe-lors-dune-lecture). Dans les deux requêtes du tour avec `read`, le modèle, les instructions, le schéma `read` et les messages déjà envoyés sont identiques. Seule la relance ajoute `function_call`, puis `function_call_output` avec la ligne autorisée.
- [ ] Après une lecture d’essai réussie avec Ollama, ouvrir `/context`. Deux inférences sont détaillées avec leurs mesures d’entrée, de sortie, de cache et leur taux. L’occupation, si elle est renseignée, est la somme de l’entrée et de la sortie de la relance. Un cache nul ou inconnu est valable.
- [ ] Obtenir ensuite une réponse sans outil dans la même session, puis ouvrir `/context`. Le détail du dernier tour ne contient plus qu’une inférence.
